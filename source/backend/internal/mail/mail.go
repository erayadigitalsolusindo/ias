// Package mail sends transactional email over SMTP.
package mail

import (
	"context"
	"fmt"
	"net/mail"
	"net/smtp"
	"strings"
)

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

type SMTP struct{ Addr, From string }

// Send is plain-text, no auth/TLS: fine for dev Mailpit.
// shortcut: no SMTP auth/STARTTLS, add before using a real relay in staging/prod.
func (s SMTP) Send(_ context.Context, to, subject, body string) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return err
	}
	if strings.ContainsAny(to+subject, "\r\n") {
		return fmt.Errorf("invalid header")
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s", s.From, to, subject, body)
	return smtp.SendMail(s.Addr, nil, from.Address, []string{to}, []byte(msg))
}
