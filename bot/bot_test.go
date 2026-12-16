package bot

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fluffle/goirc/client"
)

var testTLSCert tls.Certificate

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "goircbot-test-*")
	if err != nil {
		panic(err)
	}
	cert, caPEM := generateSelfSignedTLS()
	testTLSCert = cert
	caFile := filepath.Join(dir, "ca.pem")
	if err := os.WriteFile(caFile, caPEM, 0600); err != nil {
		os.RemoveAll(dir)
		panic(err)
	}
	if err := flag.Set("cacerts", caFile); err != nil {
		os.RemoveAll(dir)
		panic(err)
	}
	disconnectDelay = 50 * time.Millisecond
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func generateSelfSignedTLS() (tls.Certificate, []byte) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "127.0.0.1"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}, caPEM
}

func TestParseServer(t *testing.T) {
	tests := []struct {
		input   string
		want    server
		wantErr bool
	}{
		{
			input: "irc://irc.example.com",
			want:  server{host: "irc.example.com", port: "6667", tls: false},
		},
		{
			input: "ircs://irc.example.com",
			want:  server{host: "irc.example.com", port: "6697", tls: true},
		},
		{
			input: "ircs://irc.example.com/",
			want:  server{host: "irc.example.com", port: "6697", tls: true},
		},
		{
			input: "irc://irc.example.com:6668",
			want:  server{host: "irc.example.com", port: "6668", tls: false},
		},
		{
			input: "ircs://irc.example.com:6698",
			want:  server{host: "irc.example.com", port: "6698", tls: true},
		},
		{
			input: "irc://127.0.0.1:6667",
			want:  server{host: "127.0.0.1", port: "6667", tls: false},
		},
		{
			input: "ircs://127.0.0.1",
			want:  server{host: "127.0.0.1", port: "6697", tls: true},
		},
		{
			input: "irc://[::1]",
			want:  server{host: "::1", port: "6667", tls: false},
		},
		{
			input: "ircs://[::1]",
			want:  server{host: "::1", port: "6697", tls: true},
		},
		{
			input: "irc://[::1]:6668",
			want:  server{host: "::1", port: "6668", tls: false},
		},
		{
			input: "ircs://[::1]:6698",
			want:  server{host: "::1", port: "6698", tls: true},
		},
		// Invalid servers (including missing scheme)
		{input: "", wantErr: true},
		{input: "irc.example.com", wantErr: true},
		{input: "irc.example.com:6667", wantErr: true},
		{input: "http://irc.example.com", wantErr: true},
		{input: "irc://", wantErr: true},
		{input: "irc://:6667", wantErr: true},
		{input: "irc://irc.example.com:", wantErr: true},
		{input: "irc://irc.example.com:abc", wantErr: true},
		{input: "irc://irc.example.com:+6697", wantErr: true},
		{input: "irc://user:pass@irc.example.com", wantErr: true},
		{input: "irc://irc.example.com/path", wantErr: true},
		{input: "irc://[::1]:", wantErr: true},
		{input: "irc://[::1", wantErr: true},
	}

	for _, tc := range tests {
		got, err := parseServer(tc.input)
		if tc.wantErr {
			if err == nil {
				t.Errorf("parseServer(%q) = %+v, want error", tc.input, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("parseServer(%q) unexpected error: %v", tc.input, err)
			continue
		}
		if got != tc.want {
			t.Errorf("parseServer(%q) = %+v, want %+v", tc.input, got, tc.want)
		}
	}
}

func TestNewBotOptionsServer(t *testing.T) {
	if _, err := NewBotOptions(); err == nil {
		t.Fatal("NewBotOptions() without servers succeeded, want error")
	}
	if _, err := NewBotOptions(Server()); err == nil {
		t.Fatal("NewBotOptions(Server()) succeeded, want error")
	}
	if _, err := NewBotOptions(Server("")); err == nil {
		t.Fatal("NewBotOptions(Server(\"\")) succeeded, want error")
	}
	if _, err := NewBotOptions(Server("irc.example.com")); err == nil {
		t.Fatal("NewBotOptions(Server(\"irc.example.com\")) without scheme succeeded, want error")
	}
	if _, err := NewBotOptions(Server("irc://irc1.example.com", "http://bad.example.com")); err == nil {
		t.Fatal("NewBotOptions with invalid server succeeded, want error")
	}

	// Single and variadic Server() calls, plus slice unpacking.
	b1, err := NewBotOptions(
		Server("ircs://irc1.example.com", "irc://irc2.example.com:6668"),
		Server([]string{"ircs://irc3.example.com:6698"}...),
	)
	if err != nil {
		t.Fatalf("NewBotOptions(Server) failed: %v", err)
	}
	impl1 := b1.(*botImpl)
	want1 := []server{
		{host: "irc1.example.com", port: "6697", tls: true},
		{host: "irc2.example.com", port: "6668", tls: false},
		{host: "irc3.example.com", port: "6698", tls: true},
	}
	if !reflect.DeepEqual(impl1.servers, want1) {
		t.Errorf("servers = %+v, want %+v", impl1.servers, want1)
	}
	if got := b1.Conn().Config().Server; got != "irc1.example.com:6697" {
		t.Errorf("Config().Server = %q, want %q", got, "irc1.example.com:6697")
	}
	if !b1.Conn().Config().SSL {
		t.Error("Config().SSL = false, want true")
	}
	if b1.Conn().Config().SSLConfig == nil || b1.Conn().Config().SSLConfig.ServerName != "irc1.example.com" {
		t.Errorf("Config().SSLConfig = %+v, want ServerName=irc1.example.com", b1.Conn().Config().SSLConfig)
	}
}

func TestDeprecatedHostAndSSL(t *testing.T) {
	tests := []struct {
		name     string
		opts     []Option
		want     server
		wantHost string
	}{
		{
			name:     "SSL before Host",
			opts:     []Option{SSL(true), Host("irc.example.com:6697")},
			want:     server{host: "irc.example.com", port: "6697", tls: true},
			wantHost: "irc.example.com",
		},
		{
			name:     "Host before SSL",
			opts:     []Option{Host("irc.example.com"), SSL(true)},
			want:     server{host: "irc.example.com", port: "6697", tls: true},
			wantHost: "irc.example.com",
		},
		{
			name:     "Host without SSL",
			opts:     []Option{Host("irc.example.com:6668")},
			want:     server{host: "irc.example.com", port: "6668", tls: false},
			wantHost: "",
		},
		{
			name:     "Bare IPv6 Host with SSL",
			opts:     []Option{Host("::1"), SSL(true)},
			want:     server{host: "::1", port: "6697", tls: true},
			wantHost: "::1",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			b, err := NewBotOptions(tc.opts...)
			if err != nil {
				t.Fatalf("NewBotOptions failed: %v", err)
			}
			impl := b.(*botImpl)
			if !reflect.DeepEqual(impl.servers, []server{tc.want}) {
				t.Errorf("servers = %+v, want %+v", impl.servers, []server{tc.want})
			}
			if b.Conn().Config().SSL != tc.want.tls {
				t.Errorf("Config().SSL = %v, want %v", b.Conn().Config().SSL, tc.want.tls)
			}
			if tc.want.tls {
				if b.Conn().Config().SSLConfig == nil || b.Conn().Config().SSLConfig.ServerName != tc.wantHost {
					t.Errorf("Config().SSLConfig = %+v, want ServerName=%q", b.Conn().Config().SSLConfig, tc.wantHost)
				}
			}
		})
	}

	if _, err := NewBotOptions(Host("")); err == nil {
		t.Fatal("NewBotOptions(Host(\"\")) succeeded, want error")
	}

	b := NewBot("irc.example.com", true, "nick", "ident", []string{"#chan"})
	if b == nil || b.Conn().Config().Server != "irc.example.com:6697" || !b.Conn().Config().SSL {
		t.Fatalf("NewBot produced unexpected config: %+v", b)
	}
}

// closedAddr returns a TCP address that immediately refuses connections.
func closedAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// startFakeIRCServer starts a minimal IRC server on ln. It waits for NICK and
// USER registration lines before sending 001 Welcome, then closes the
// connection when the client sends QUIT or when closeClient is closed.
func startFakeIRCServer(t *testing.T, ln net.Listener, ready chan<- struct{}, closeClient <-chan struct{}) func() {
	t.Helper()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Add(1)
			go func(conn net.Conn) {
				defer wg.Done()
				defer conn.Close()
				done := make(chan struct{})
				if closeClient != nil {
					go func() {
						select {
						case <-closeClient:
							conn.Close()
						case <-done:
						}
					}()
				}
				var gotNick, gotUser, welcomed bool
				sc := bufio.NewScanner(conn)
				for sc.Scan() {
					line := sc.Text()
					switch {
					case strings.HasPrefix(line, "NICK "):
						gotNick = true
					case strings.HasPrefix(line, "USER "):
						gotUser = true
					case strings.HasPrefix(line, "MODE "):
						if ready != nil {
							select {
							case ready <- struct{}{}:
							default:
							}
						}
					case strings.HasPrefix(line, "QUIT"):
						close(done)
						return
					}
					if gotNick && gotUser && !welcomed {
						welcomed = true
						_, _ = conn.Write([]byte(":fakeirc 001 goircbot :Welcome\r\n"))
					}
				}
				close(done)
			}(c)
		}
	}()
	return func() {
		ln.Close()
		wg.Wait()
	}
}

func TestRunFailoverAndReconnect(t *testing.T) {
	down := closedAddr(t)

	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	ready1 := make(chan struct{}, 1)
	drop1 := make(chan struct{})
	stop1 := startFakeIRCServer(t, ln1, ready1, drop1)
	defer stop1()

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	ready2 := make(chan struct{}, 1)
	stop2 := startFakeIRCServer(t, ln2, ready2, nil)
	defer stop2()

	b, err := NewBotOptions(Server(
		"irc://"+down,
		"irc://"+ln1.Addr().String(),
		"irc://"+ln2.Addr().String(),
	))
	if err != nil {
		t.Fatalf("NewBotOptions: %v", err)
	}
	b.Conn().Config().Flood = true

	connected := make(chan string, 4)
	b.HandleFunc("connected", func(conn *client.Conn, line *client.Line) {
		connected <- conn.Config().Server
	})

	runDone := make(chan struct{})
	go func() {
		b.Run()
		close(runDone)
	}()

	// Should skip down server immediately and connect to ln1.
	select {
	case srv := <-connected:
		if srv != ln1.Addr().String() {
			t.Fatalf("first connected server = %q, want %q", srv, ln1.Addr().String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for first connection")
	}
	<-ready1

	// Drop ln1; bot should rotate to ln2.
	close(drop1)
	select {
	case srv := <-connected:
		if srv != ln2.Addr().String() {
			t.Fatalf("second connected server = %q, want %q", srv, ln2.Addr().String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for failover connection")
	}
	<-ready2

	b.Quit("bye")
	select {
	case <-runDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Run to exit after Quit")
	}
}

func TestRunMixedTLSAndPlain(t *testing.T) {
	tlsLn, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{testTLSCert},
	})
	if err != nil {
		t.Fatalf("tls.Listen: %v", err)
	}
	readyTLS := make(chan struct{}, 1)
	dropTLS := make(chan struct{})
	stopTLS := startFakeIRCServer(t, tlsLn, readyTLS, dropTLS)
	defer stopTLS()

	plainLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}
	readyPlain := make(chan struct{}, 1)
	stopPlain := startFakeIRCServer(t, plainLn, readyPlain, nil)
	defer stopPlain()

	b, err := NewBotOptions(Server(
		"ircs://"+tlsLn.Addr().String(),
		"irc://"+plainLn.Addr().String(),
	))
	if err != nil {
		t.Fatalf("NewBotOptions: %v", err)
	}
	b.Conn().Config().Flood = true

	type connEvent struct {
		server string
		tls    bool
	}
	connected := make(chan connEvent, 4)
	b.HandleFunc("connected", func(conn *client.Conn, line *client.Line) {
		connected <- connEvent{server: conn.Config().Server, tls: conn.Config().SSL}
	})

	runDone := make(chan struct{})
	go func() {
		b.Run()
		close(runDone)
	}()

	// First server should connect over TLS via ircs://.
	select {
	case ev := <-connected:
		if ev.server != tlsLn.Addr().String() || !ev.tls {
			t.Fatalf("first event = %+v, want server=%q tls=true", ev, tlsLn.Addr().String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for TLS connection")
	}
	<-readyTLS

	// Drop TLS server; bot should fail over to plain server via irc://.
	close(dropTLS)
	select {
	case ev := <-connected:
		if ev.server != plainLn.Addr().String() || ev.tls {
			t.Fatalf("second event = %+v, want server=%q tls=false", ev, plainLn.Addr().String())
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for plain failover connection")
	}
	<-readyPlain

	b.Quit("bye")
	select {
	case <-runDone:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for Run to exit after Quit")
	}
}

func TestRunQuitDuringReconnectBackoff(t *testing.T) {
	b, err := NewBotOptions(Server("irc://"+closedAddr(t), "irc://"+closedAddr(t)))
	if err != nil {
		t.Fatalf("NewBotOptions: %v", err)
	}

	runDone := make(chan struct{})
	go func() {
		b.Run()
		close(runDone)
	}()

	time.Sleep(50 * time.Millisecond)
	b.Quit("bye")

	select {
	case <-runDone:
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not exit promptly after Quit during backoff")
	}
}
