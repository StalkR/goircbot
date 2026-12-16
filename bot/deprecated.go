package bot

import (
	"net"
	"strings"
)

// Host is an option to configure the IRC server host.
//
// Deprecated: use Server instead; will be removed after 2027-03-01.
func Host(host string) func(*botImpl) {
	return func(b *botImpl) { b.deprecatedHost = host }
}

// SSL is an option to configure TLS on the connection.
//
// Deprecated: use Server with ircs:// scheme instead; will be removed after 2027-03-01.
func SSL(ssl bool) func(*botImpl) {
	return func(b *botImpl) { b.deprecatedSSL = ssl }
}

// NewBot creates a new Bot implementation with a set of parameters.
//
// Deprecated: use NewBotOptions instead; will be removed after 2027-03-01.
func NewBot(host string, ssl bool, nick, ident string, channels []string) Bot {
	b, _ := NewBotOptions(Host(host), Nick(nick), SSL(ssl), Ident(ident), Channels(channels))
	return b
}

// NewBotWithProxy creates a new Bot implementation with a set of parameters including a proxy.
//
// Deprecated: use NewBotOptions instead; will be removed after 2027-03-01.
func NewBotWithProxy(host string, ssl bool, nick, ident string, channels []string, proxy string) Bot {
	b, _ := NewBotOptions(Host(host), Nick(nick), SSL(ssl), Ident(ident), Proxy(proxy), Channels(channels))
	return b
}

func (b *botImpl) applyDeprecatedHost() {
	if b.deprecatedHost == "" {
		return
	}
	host := b.deprecatedHost
	if !strings.Contains(host, "://") {
		if ip := net.ParseIP(host); ip != nil && strings.Contains(host, ":") {
			host = "[" + host + "]"
		}
		scheme := "irc://"
		if b.deprecatedSSL {
			scheme = "ircs://"
		}
		host = scheme + host
	}
	Server(host)(b)
}
