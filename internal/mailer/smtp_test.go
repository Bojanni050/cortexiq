package mailer

import (
	"bufio"
	"context"
	"crypto/tls"
	"net"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// fakeServer speaks just enough SMTP for one message. It returns the port and,
// once the client is done, everything it received in the clear after the TLS
// handshake.
func fakeServer(t *testing.T, offerTLS bool) (int, <-chan string) {
	t.Helper()
	web := httptest.NewTLSServer(nil)
	cert := web.TLS.Certificates[0]
	web.Close()

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = l.Close() })
	got := make(chan string, 1)
	go func() {
		var seen strings.Builder
		defer func() { got <- seen.String() }()
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		r := bufio.NewReader(conn)
		say := func(s string) { _, _ = conn.Write([]byte(s + "\r\n")) }
		say("220 fake")
		secure, data := false, false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if secure {
				seen.WriteString(line)
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case data:
				if cmd == "." {
					data = false
					say("250 ok")
				}
			case strings.HasPrefix(cmd, "EHLO"):
				if offerTLS && !secure {
					say("250-fake\r\n250 STARTTLS")
				} else {
					say("250-fake\r\n250 AUTH PLAIN")
				}
			case cmd == "STARTTLS":
				say("220 go")
				tc := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}})
				conn, r, secure = tc, bufio.NewReader(tc), true
			case strings.HasPrefix(cmd, "AUTH"):
				say("235 ok")
			case cmd == "DATA":
				data = true
				say("354 go")
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	n, _ := strconv.Atoi(port)
	return n, got
}

func TestSend(t *testing.T) {
	port, got := fakeServer(t, true)
	s := SMTP{Host: "127.0.0.1", Port: port, Username: "u", Password: "p", From: "cortex@example.com",
		TLS: &tls.Config{InsecureSkipVerify: true}}
	if err := s.Send(context.Background(), "anna@example.com", "Inloggen", "regel een\nregel twee\n"); err != nil {
		t.Fatalf("Send: %v", err)
	}
	seen := <-got
	for _, want := range []string{"AUTH PLAIN", "MAIL FROM:<cortex@example.com>", "RCPT TO:<anna@example.com>", "Subject: Inloggen\r\n", "\r\nregel een\r\nregel twee\r\n"} {
		if !strings.Contains(seen, want) {
			t.Errorf("missing %q in:\n%s", want, seen)
		}
	}
}

func TestSendRefusesWithoutTLS(t *testing.T) {
	port, _ := fakeServer(t, false)
	s := SMTP{Host: "127.0.0.1", Port: port, Username: "u", Password: "p", From: "cortex@example.com"}
	if err := s.Send(context.Background(), "anna@example.com", "x", "y"); err == nil || !strings.Contains(err.Error(), "starttls") {
		t.Fatalf("Send without TLS: %v", err)
	}
}

func TestSendRefusesHeaderInjection(t *testing.T) {
	if err := (SMTP{}).Send(context.Background(), "anna@example.com", "x\r\nBcc: other@example.com", "y"); err == nil {
		t.Fatal("a subject with a line break was accepted")
	}
}
