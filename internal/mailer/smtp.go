// Package mailer sends plain text mail through one SMTP account, over TLS only.
package mailer

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// implicitTLSPort is where a server expects TLS from the first byte; on every
// other port the connection is upgraded with STARTTLS.
const implicitTLSPort = 465

// SMTP is the account mail is sent from.
type SMTP struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	// TLS overrides the TLS settings; nil verifies the certificate against Host.
	TLS *tls.Config
}

// Send delivers one message. It never sends the password or the message over a
// connection that is not encrypted.
func (s SMTP) Send(ctx context.Context, to, subject, body string) error {
	if _, err := mail.ParseAddress(to); err != nil || strings.ContainsAny(to+subject, "\r\n") {
		return errors.New("mail: invalid recipient or subject")
	}
	tlsConfig := s.TLS
	if tlsConfig == nil {
		tlsConfig = &tls.Config{ServerName: s.Host, MinVersion: tls.VersionTLS12}
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return fmt.Errorf("mail: connect: %w", err)
	}
	deadline, _ := ctx.Deadline()
	_ = conn.SetDeadline(deadline)
	if s.Port == implicitTLSPort {
		conn = tls.Client(conn, tlsConfig)
	}
	c, err := smtp.NewClient(conn, s.Host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("mail: greet: %w", err)
	}
	defer func() { _ = c.Close() }()

	if s.Port != implicitTLSPort {
		if err := c.StartTLS(tlsConfig); err != nil {
			return fmt.Errorf("mail: starttls: %w", err)
		}
	}
	// PlainAuth only knows the connection is encrypted after a STARTTLS of its
	// own, so on the implicit TLS port it is told here.
	if err := c.Auth(overTLS{smtp.PlainAuth("", s.Username, s.Password, s.Host)}); err != nil {
		return fmt.Errorf("mail: sign in: %w", err)
	}
	if err := c.Mail(s.From); err != nil {
		return fmt.Errorf("mail: sender: %w", err)
	}
	if err := c.Rcpt(to); err != nil {
		return fmt.Errorf("mail: recipient: %w", err)
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("mail: data: %w", err)
	}
	if _, err := w.Write(s.message(to, subject, body)); err != nil {
		return fmt.Errorf("mail: write: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("mail: send: %w", err)
	}
	return c.Quit()
}

type overTLS struct{ smtp.Auth }

func (a overTLS) Start(server *smtp.ServerInfo) (string, []byte, error) {
	info := *server
	info.TLS = true
	return a.Auth.Start(&info)
}

func (s SMTP) message(to, subject, body string) []byte {
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	domain := s.From[strings.LastIndexByte(s.From, '@')+1:]
	headers := []string{
		"From: CortexIQ <" + s.From + ">",
		"To: <" + to + ">",
		"Subject: " + mime.QEncoding.Encode("utf-8", subject),
		"Date: " + time.Now().Format(time.RFC1123Z),
		"Message-ID: <" + hex.EncodeToString(id) + "@" + domain + ">",
		"MIME-Version: 1.0",
		"Content-Type: text/plain; charset=utf-8",
		"Content-Transfer-Encoding: 8bit",
	}
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + strings.ReplaceAll(body, "\n", "\r\n"))
}
