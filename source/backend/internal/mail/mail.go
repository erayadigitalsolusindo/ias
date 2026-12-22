// Package mail sends transactional email over SMTP.
package mail

import (
	"context"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"strings"
)

type Sender interface {
	Send(ctx context.Context, to, subject, body string) error
}

type SMTP struct {
	Addr, From     string
	User, Password string                       // kosong = tanpa login (Mailpit dev)
	Name           func(context.Context) string // opsional: nama pengirim pengganti nama di From; "" = pakai From
}

// Send is plain-text. STARTTLS dipakai bila server menawarkannya; login ditolak pustaka bila koneksi tidak terenkripsi.
// shortcut: hanya STARTTLS (port 587), tambah TLS langsung bila penyedia hanya punya port 465.
func (s SMTP) Send(ctx context.Context, to, subject, body string) error {
	from, err := mail.ParseAddress(s.From)
	if err != nil {
		return err
	}
	if strings.ContainsAny(to+subject, "\r\n") {
		return fmt.Errorf("invalid header")
	}
	if s.Name != nil {
		if n := s.Name(ctx); n != "" {
			from.Name = n
		}
	}
	var auth smtp.Auth
	if s.User != "" {
		host, _, err := net.SplitHostPort(s.Addr)
		if err != nil {
			return err
		}
		auth = smtp.PlainAuth("", s.User, s.Password, host)
	}
	msg := fmt.Sprintf("From: %s\r\nTo: %s\r\nSubject: %s\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n%s", from, to, mime.QEncoding.Encode("utf-8", subject), body)
	return smtp.SendMail(s.Addr, auth, from.Address, []string{to}, []byte(msg))
}
