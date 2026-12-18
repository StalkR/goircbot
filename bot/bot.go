// Package bot implements an IRC bot with plugins.
package bot

import (
	"fmt"
	"log"
	"net"
	"net/url"
	"sort"
	"sync"
	"time"

	"github.com/StalkR/goircbot/lib/tls"
	"github.com/fluffle/goirc/client"
	"github.com/fluffle/goirc/state"
)

// Bot represents an IRC bot, with IRC client object, settings, commands.
type Bot interface {
	Run()                                                     // Run bot, reconnect if disconnect.
	Quit(msg string)                                          // Quit bot from IRC with a msg.
	Commands() *Commands                                      // For plugins to Add/Del commands.
	Action(t, msg string)                                     // Shortcut to Conn().Action()
	Connected() bool                                          // Shortcut to Conn().Connected()
	HandleFunc(n string, h client.HandlerFunc) client.Remover // Shortcut to Conn().HandleFunc()
	Invite(nick, channel string)                              // Shortcut to Conn().Nick()
	Join(c string)                                            // Shortcut to Conn().Join()
	Me() *state.Nick                                          // Shortcut to Conn().Me()
	Mode(t string, m ...string)                               // Shortcut to Conn().Mode()
	Nick(nick string)                                         // Shortcut to Conn().Nick()
	Notice(t, msg string)                                     // Shortcut to Conn().Notice()
	Part(c string, m ...string)                               // Shortcut to Conn().Part()
	Privmsg(t, msg string)                                    // Shortcut to Conn().Privmsg()
	Conn() *client.Conn                                       // Conn returns the underlying goirc client connection.
	Channels() []string                                       // Channels returns list of channels which bot has joined.
	CommandPrefix() string                                    // Return's the bot's prefix used to specify commands
}

// server holds a parsed IRC server connection target.
type server struct {
	host string
	port string
	tls  bool
}

// parseServer parses a server address in irc[s]://host[:port] format
// (default port 6667 for irc, 6697 for ircs).
func parseServer(s string) (server, error) {
	u, err := url.Parse(s)
	if err != nil {
		return server{}, fmt.Errorf("invalid server %q: %v", s, err)
	}
	useTLS := false
	switch u.Scheme {
	case "irc":
	case "ircs":
		useTLS = true
	default:
		return server{}, fmt.Errorf("unsupported scheme %q in %q (want irc or ircs)", u.Scheme, s)
	}
	if u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return server{}, fmt.Errorf("invalid server %q", s)
	}
	host, port, err := net.SplitHostPort(u.Host)
	if err != nil {
		host = u.Hostname()
		port = "6667"
		if useTLS {
			port = "6697"
		}
	}
	if host == "" || port == "" {
		return server{}, fmt.Errorf("invalid server %q", s)
	}
	return server{
		host: host,
		port: port,
		tls:  useTLS,
	}, nil
}

// NewBotOptions creates a new Bot implementation with options.
func NewBotOptions(options ...Option) (Bot, error) {
	cfg := &client.Config{
		Me:          &state.Nick{Nick: "goircbot"},
		NewNick:     func(s string) string { return s + "_" },
		ReNickDelay: 1 * time.Second,
		PingFreq:    3 * time.Minute,
		QuitMessage: "I have to go.",
		Server:      "",
		SSL:         false,
		SSLConfig:   nil,
		Version:     "Powered by GoIRCBot",
		Recover:     (*client.Conn).LogPanic,
		SplitLen:    450, // default is the same as goirc's unexported defaultLimit
		Proxy:       "",
		Pass:        "",
		Timeout:     time.Minute,
	}

	b := &botImpl{
		config:        cfg,
		done:          make(chan struct{}),
		disconnected:  make(chan struct{}),
		commands:      NewCommands(),
		commandPrefix: "!",
	}

	for _, option := range options {
		option(b)
	}

	b.applyDeprecatedHost()

	if len(b.serverURLs) == 0 {
		return nil, fmt.Errorf("Server option not given")
	}

	for _, u := range b.serverURLs {
		s, err := parseServer(u)
		if err != nil {
			return nil, err
		}
		b.servers = append(b.servers, s)
	}

	b.configureServer(b.servers[0])

	if b.config.Me.Ident == "" {
		b.config.Me.Ident = b.config.Me.Nick
	}

	if b.config.Me.Name == "" {
		b.config.Me.Name = b.config.Me.Nick
	}

	b.setup()
	return b, nil
}

// Option represents a configurable option.
type Option func(*botImpl)

// Server is an option to configure one or more IRC servers in
// irc[s]://host[:port] format (default port 6667 for irc, 6697 for ircs).
// Can be called multiple times.
func Server(servers ...string) func(*botImpl) {
	return func(b *botImpl) { b.serverURLs = append(b.serverURLs, servers...) }
}

// Nick is an option to configure the bot nick.
func Nick(nick string) func(*botImpl) {
	return func(b *botImpl) { b.config.Me.Nick = nick }
}

// Ident is an option to configure the bot ident.
func Ident(ident string) func(*botImpl) {
	return func(b *botImpl) { b.config.Me.Ident = ident }
}

// RealName is an option to configure the bot real name.
func RealName(realName string) func(*botImpl) {
	return func(b *botImpl) { b.config.Me.Name = realName }
}

// Proxy is an option to configure a proxy to connect to the IRC server.
func Proxy(proxy string) func(*botImpl) {
	return func(b *botImpl) { b.config.Proxy = proxy }
}

// Password is an option to configure the IRC server password.
func Password(password string) func(*botImpl) {
	return func(b *botImpl) { b.config.Pass = password }
}

// Channels is an option to configure the channels for the bot to join.
func Channels(channels []string) func(*botImpl) {
	return func(b *botImpl) { b.channels = channels }
}

// CommandPrefix is an option to configure the prefix of commands (default is !).
func CommandPrefix(commandPrefix string) func(impl *botImpl) {
	return func(b *botImpl) { b.commandPrefix = commandPrefix }
}

// SplitLen is an option to configure the split length for some IRC commands (default is 450).
func SplitLen(n int) func(impl *botImpl) {
	return func(b *botImpl) { b.config.SplitLen = n }
}

// botImpl implements Bot.
type botImpl struct {
	config         *client.Config
	conn           *client.Conn
	serverURLs     []string
	deprecatedHost string
	deprecatedSSL  bool
	servers        []server
	done           chan struct{} // closed when Quit() is called
	doneOnce       sync.Once
	disconnected   chan struct{} // signaled on each IRC disconnect so Run() can reconnect
	commands       *Commands
	channels       []string
	commandPrefix  string
}

const reconnectDelay = time.Minute

// disconnectDelay pauses briefly before reconnecting after an unexpected disconnect.
var disconnectDelay = time.Second

func (b *botImpl) configureServer(s server) {
	b.config.Server = net.JoinHostPort(s.host, s.port)
	b.config.SSL = s.tls
	if s.tls {
		b.config.SSLConfig = tls.Config(s.host)
	} else {
		b.config.SSLConfig = nil
	}
}

func (b *botImpl) stopped() bool {
	select {
	case <-b.done:
		return true
	default:
		return false
	}
}

func (b *botImpl) sleep(d time.Duration) bool {
	if b.stopped() {
		return false
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-b.done:
		return false
	}
}

// Run starts the Bot by connecting it to IRC. It automatically reconnects.
func (b *botImpl) Run() {
	for !b.stopped() {
		connected := false
		for _, s := range b.servers {
			if b.stopped() {
				return
			}
			b.configureServer(s)
			if err := b.Conn().Connect(); err != nil {
				log.Printf("Connection error (%s): %v", b.config.Server, err)
				continue
			}
			connected = true

			// Wait for a disconnect event before reconnecting or exiting.
			<-b.disconnected
			if !b.sleep(disconnectDelay) {
				return
			}
		}
		if !connected {
			log.Printf("All servers failed - reconnecting in %v", reconnectDelay)
			if !b.sleep(reconnectDelay) {
				return
			}
		}
	}
}

// Quit quits the bot from IRC (and no reconnect).
func (b *botImpl) Quit(msg string) {
	b.doneOnce.Do(func() { close(b.done) })
	if b.conn.Connected() {
		b.conn.Quit(msg)
	}
}

// Commands returns the underlying Commands.
func (b *botImpl) Commands() *Commands { return b.commands }

// Shortcuts to b.Conn to ease mocking of Bot interface.

// Action is a shortcut to goirc connection Action().
func (b *botImpl) Action(t, msg string) { b.Conn().Action(t, msg) }

// Connected is a shortcut to goirc connection Connected().
func (b *botImpl) Connected() bool { return b.Conn().Connected() }

// HandleFunc is a shortcut to goirc connection HandleFunc().
func (b *botImpl) HandleFunc(n string, h client.HandlerFunc) client.Remover {
	return b.Conn().HandleFunc(n, h)
}

// Invite is a shortcut to goirc connection Invite().
func (b *botImpl) Invite(nick, channel string) { b.Conn().Invite(nick, channel) }

// Join is a shortcut to goirc connection Join().
func (b *botImpl) Join(c string) { b.Conn().Join(c) }

// Me is a shortcut to goirc connection Me().
func (b *botImpl) Me() *state.Nick { return b.Conn().Me() }

// Mode is a shortcut to goirc connection Mode().
func (b *botImpl) Mode(t string, m ...string) { b.Conn().Mode(t, m...) }

// Nick is a shortcut to goirc connection Nick().
func (b *botImpl) Nick(nick string) { b.Conn().Nick(nick) }

// Notice is a shortcut to goirc connection Notice().
func (b *botImpl) Notice(t, msg string) { b.Conn().Notice(t, msg) }

// Part is a shortcut to goirc connection Part().
func (b *botImpl) Part(c string, m ...string) { b.Conn().Part(c, m...) }

// Privmsg is a shortcut to goirc connection Privmsg().
func (b *botImpl) Privmsg(t, msg string) { b.Conn().Privmsg(t, msg) }

// Conn returns the goirc connection.
func (b *botImpl) Conn() *client.Conn { return b.conn }

// Channels returns a sorted list of channels the bot is currently on.
func (b *botImpl) Channels() []string {
	chans := b.Conn().Me().Channels
	channels := make([]string, 0, len(chans))
	for name := range chans {
		channels = append(channels, name)
	}
	sort.Strings(channels)
	return channels
}

func (b *botImpl) setup() {
	b.conn = client.Client(b.config)

	b.conn.EnableStateTracking()
	// On connect, mark ourselves as bot first then join channels (can be long).
	b.conn.HandleFunc("connected",
		func(conn *client.Conn, line *client.Line) {
			conn.Mode(conn.Me().Nick, "+B")
			for _, channel := range b.channels {
				conn.Join(channel)
			}
		})

	// Signal disconnect to Bot.Run so it can reconnect.
	b.conn.HandleFunc("disconnected",
		func(conn *client.Conn, line *client.Line) {
			channels := b.Channels()
			// On the first disconnect, we will remember channels. Then state is
			// reinitialized and another connection is attempted. If that one fails,
			// we end up with an empty state, so no channels and we do not want to
			// save that, it does not make much sense. So ignore empty values.
			if len(channels) > 0 {
				b.channels = channels
			}
			b.disconnected <- struct{}{}
		})

	// Print out any error from the server
	b.conn.HandleFunc("error",
		func(conn *client.Conn, line *client.Line) {
			log.Println(conn.Config().Server, line.Cmd, line.Text())
		})

	b.conn.HandleFunc("privmsg",
		func(conn *client.Conn, line *client.Line) { b.commands.Handle(b, line) })

	b.commands.Add("help", Command{
		Help:    "show commands or detailed help",
		Handler: func(e *Event) { b.commands.Help(e) },
		Pub:     true,
		Priv:    true,
		Hidden:  false})
}

func (b *botImpl) CommandPrefix() string {
	return b.commandPrefix
}
