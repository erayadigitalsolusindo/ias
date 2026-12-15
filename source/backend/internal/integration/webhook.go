package integration

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"syscall"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
)

// Jeda antar percobaan; setelah habis status menjadi 'failed'.
var backoff = []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 6 * time.Hour}

// blockedIP: webhook tidak boleh menembak jaringan internal (SSRF). Dicek saat sambungan dibuka, jadi DNS rebinding ikut tertangkap.
func blockedIP(ip net.IP) bool {
	return ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast()
}

func safeClient() *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		host, _, err := net.SplitHostPort(address)
		if err != nil || blockedIP(net.ParseIP(host)) {
			return errBlockedIP
		}
		return nil
	}}
	return &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: d.DialContext},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func signWebhook(secret, ts string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(ts + "." + string(body)))
	return hex.EncodeToString(m.Sum(nil))
}

// StartWorker mengirim antrean webhook setiap 5 detik sampai ctx selesai. client nil = klien aman bawaan.
func (s *Service) StartWorker(ctx context.Context, client *http.Client) {
	if client == nil {
		client = safeClient()
	}
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := s.deliverDue(ctx, client); err != nil {
					slog.Error("webhook worker", "err", err)
				}
			}
		}
	}()
}

// deliverDue mengklaim baris jatuh tempo (sewa 2 menit supaya instance lain tidak ikut mengirim), lalu mengirim di luar transaksi.
func (s *Service) deliverDue(ctx context.Context, client *http.Client) error {
	rows, err := s.pool.Query(ctx, `SELECT id, event, payload, attempts, url, secret_sealed, active FROM webhook_claim_due(20)`)
	if err != nil {
		return err
	}
	type job struct {
		id       uuid.UUID
		event    string
		payload  string
		attempts int
		url      string
		sealed   []byte
		active   bool
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.event, &j.payload, &j.attempts, &j.url, &j.sealed, &j.active); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, j := range jobs {
		status, derr := 0, error(nil)
		if !j.active {
			derr = errors.New("endpoint nonaktif")
		} else {
			status, derr = s.post(ctx, client, j.id, j.event, j.url, j.sealed, []byte(j.payload))
		}
		if derr == nil && status >= 200 && status < 300 {
			_, err = s.pool.Exec(ctx, `SELECT webhook_finish($1, 'delivered', $2, NULL, 0)`, j.id, status)
		} else {
			msg := fmt.Sprintf("HTTP %d", status)
			if derr != nil {
				msg = derr.Error()
			}
			if len(msg) > 200 {
				msg = msg[:200]
			}
			next := "failed"
			if j.attempts < len(backoff) {
				next = "pending"
			}
			wait := backoff[min(j.attempts, len(backoff)-1)]
			_, err = s.pool.Exec(ctx, `SELECT webhook_finish($1, $2, $3, $4, $5)`, j.id, next, status, msg, int(wait.Seconds()))
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) post(ctx context.Context, c *http.Client, id uuid.UUID, event, url string, sealed, body []byte) (int, error) {
	secret, err := auth.Open(s.secret, sealed)
	if err != nil {
		return 0, err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "SIAK-Webhook/1")
	req.Header.Set("X-Siak-Event", event)
	req.Header.Set("X-Siak-Delivery", id.String())
	req.Header.Set("X-Siak-Signature", "t="+ts+",v1="+signWebhook(string(secret), ts, body))
	res, err := c.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	return res.StatusCode, nil
}
