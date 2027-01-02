// Package mailer sends transactional email over SMTP (Mailpit in dev).
package mailer

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// Config configures the SMTP sender.
type Config struct {
	Host       string
	Port       int
	Username   string
	Password   string
	Encryption string // "", "ssl"/"smtps" for implicit TLS; STARTTLS is used when advertised
	From       string
	Timeout    time.Duration
}

// Sender sends email via SMTP.
type Sender struct {
	cfg Config
}

// New builds a Sender. A zero Host yields a disabled sender whose Send
// returns an error so callers can decide to skip email gracefully.
func New(cfg Config) *Sender {
	if cfg.Port <= 0 {
		cfg.Port = 1025
	}
	if strings.TrimSpace(cfg.From) == "" {
		cfg.From = "no-reply@edulink.local"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	return &Sender{cfg: cfg}
}

// Enabled reports whether an SMTP host is configured.
func (s *Sender) Enabled() bool {
	return s != nil && strings.TrimSpace(s.cfg.Host) != ""
}

// Send delivers a plain-text email to a single recipient.
func (s *Sender) Send(_ context.Context, to, subject, body string) error {
	if !s.Enabled() {
		return fmt.Errorf("smtp host is not configured")
	}
	to = strings.TrimSpace(to)
	if to == "" {
		return fmt.Errorf("recipient email is required")
	}
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	msg := []byte("From: " + s.cfg.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: " + subject + "\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n\r\n" + body)

	var auth smtp.Auth
	if s.cfg.Username != "" {
		auth = smtp.PlainAuth("", s.cfg.Username, s.cfg.Password, s.cfg.Host)
	}
	enc := strings.ToLower(strings.TrimSpace(s.cfg.Encryption))
	if enc == "ssl" || enc == "smtps" {
		return sendTLS(addr, auth, s.cfg.From, []string{to}, msg, s.cfg.Timeout)
	}
	return smtp.SendMail(addr, auth, s.cfg.From, []string{to}, msg)
}

func sendTLS(addr string, auth smtp.Auth, from string, to []string, msg []byte, timeout time.Duration) error {
	d := &net.Dialer{Timeout: timeout}
	conn, err := tlsDial(d, addr)
	if err != nil {
		return err
	}
	client, err := smtp.NewClient(conn, hostOf(addr))
	if err != nil {
		return err
	}
	defer func() { _ = client.Close() }()
	if auth != nil {
		if err := client.Auth(auth); err != nil {
			return err
		}
	}
	if err := client.Mail(from); err != nil {
		return err
	}
	for _, rcpt := range to {
		if err := client.Rcpt(rcpt); err != nil {
			return err
		}
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	return w.Close()
}

func tlsDial(d *net.Dialer, addr string) (net.Conn, error) {
	return tls.DialWithDialer(d, "tcp", addr, &tls.Config{ServerName: hostOf(addr), MinVersion: tls.VersionTLS12})
}

func hostOf(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}
	return host
}
