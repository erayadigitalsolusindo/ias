package mail

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
)

// Nama pengirim diganti nama merek (termasuk huruf non-ASCII) sedangkan alamatnya tetap dari MAIL_FROM.
func TestSendBrandName(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	got := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		var data strings.Builder
		fmt.Fprint(c, "220 x\r\n")
		for sc, in := bufio.NewScanner(c), false; sc.Scan(); {
			switch line := sc.Text(); {
			case in && line == ".":
				in = false
				got <- data.String()
				fmt.Fprint(c, "250 ok\r\n")
			case in:
				data.WriteString(line + "\n")
			case line == "DATA":
				in = true
				fmt.Fprint(c, "354 go\r\n")
			case line == "QUIT":
				fmt.Fprint(c, "221 bye\r\n")
				return
			default:
				fmt.Fprint(c, "250 ok\r\n")
			}
		}
	}()
	s := SMTP{Addr: l.Addr().String(), From: "Lama <noreply@klien.id>", Name: func(context.Context) string { return "Klién" }}
	if err := s.Send(context.Background(), "a@b.id", "Undangan Klién", "isi"); err != nil {
		t.Fatal(err)
	}
	m := <-got
	for _, want := range []string{"From: =?utf-8?q?Kli=C3=A9n?= <noreply@klien.id>\n", "Subject: =?utf-8?q?Undangan_Kli=C3=A9n?=\n"} {
		if !strings.Contains(m, want) {
			t.Fatalf("missing %q in\n%s", want, m)
		}
	}
	s.User, s.Password, s.Addr = "u", "p", "tanpa-port"
	if err := s.Send(context.Background(), "a@b.id", "x", "y"); err == nil {
		t.Fatal("bad address accepted")
	}
}
