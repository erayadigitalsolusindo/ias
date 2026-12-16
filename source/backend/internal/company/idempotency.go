package company

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/db"
)

// Idempotency-Key (NFR-05): POST yang dikirim ulang dengan kunci yang sama tidak membuat dokumen kedua, melainkan menerima
// balasan pertama. Kunci diklaim di dalam transaksi tulis pertama (Do), jadi permintaan yang ditolak tidak memakan kunci.

type idemCtx struct{}

type idemReq struct {
	key      string
	hash     []byte
	done     bool // transaksi yang memuat klaim sudah commit
	conflict bool // kunci sudah dipakai permintaan lain
}

var errIdemUsed = fmt.Errorf("idempotency key used: %w", ErrConflict)

func (q *idemReq) claim(ctx context.Context, tx pgx.Tx, cl auth.Claims) error {
	if !q.conflict {
		// Kiriman bersamaan menunggu di sini sampai yang pertama commit atau batal.
		tag, err := tx.Exec(ctx, `INSERT INTO idempotency_keys (company_id, account_id, key, request_hash) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`,
			cl.Company, cl.Account, q.key, q.hash)
		if err != nil {
			return err
		}
		q.conflict = tag.RowsAffected() == 0
	}
	if q.conflict {
		return errIdemUsed
	}
	return nil
}

// bufWriter menahan balasan sampai hasilnya tercatat.
type bufWriter struct {
	h    http.Header
	code int
	buf  bytes.Buffer
}

func (b *bufWriter) Header() http.Header { return b.h }
func (b *bufWriter) WriteHeader(code int) {
	if b.code == 0 {
		b.code = code
	}
}
func (b *bufWriter) Write(p []byte) (int, error) {
	b.WriteHeader(http.StatusOK)
	return b.buf.Write(p)
}

func validIdemKey(k string) bool {
	for _, c := range []byte(k) {
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return len(k) >= 8 && len(k) <= 200
}

// Idempotent dipasang setelah identitas diketahui (RequireAuth atau kunci API). Tanpa header, permintaan berjalan seperti biasa.
func (s *Service) Idempotent(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, cl := r.Header.Get("Idempotency-Key"), auth.FromContext(r.Context())
		if r.Method != http.MethodPost || key == "" || cl.Company == uuid.Nil {
			next.ServeHTTP(w, r)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil || !validIdemKey(key) {
			fail(w, ErrInvalid)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		sum := sha256.Sum256(append([]byte(r.URL.RequestURI()+"\n"), body...))
		q := &idemReq{key: key, hash: sum[:]}
		if found, err := s.replay(w, r, cl, q); err != nil || found {
			if err != nil {
				fail(w, err)
			}
			return
		}
		out := &bufWriter{h: w.Header()}
		next.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), idemCtx{}, q)))
		if q.conflict {
			if found, err := s.replay(w, r, cl, q); err != nil || !found {
				fail(w, errors.Join(err, errIdemUsed))
			}
			return
		}
		// 5xx setelah commit tidak dicatat: pengulangannya mendapat IDEMPOTENCY_PENDING, bukan galat yang diputar ulang.
		if q.done && out.code < 500 {
			// Klien yang sudah putus justru kasus yang harus tertangani: pencatatan tidak ikut batal.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
			if err := s.saveReply(ctx, cl, q, out); err != nil {
				slog.Error("idempotency", "err", err)
			}
			cancel()
		}
		if out.code == 0 {
			out.code = http.StatusOK
		}
		w.WriteHeader(out.code)
		_, _ = w.Write(out.buf.Bytes())
	})
}

func (s *Service) saveReply(ctx context.Context, cl auth.Claims, q *idemReq, out *bufWriter) error {
	return db.WithCompany(ctx, s.pool, cl.Company, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE idempotency_keys SET status=$3, response=$4 WHERE account_id=$1 AND key=$2`, cl.Account, q.key, out.code, out.buf.Bytes()); err != nil {
			return err
		}
		// Kunci berlaku 7 hari; yang lama dibuang sedikit demi sedikit di sini.
		_, err := tx.Exec(ctx, `DELETE FROM idempotency_keys WHERE (company_id, account_id, key) IN (SELECT company_id, account_id, key FROM idempotency_keys
			WHERE created_at < now() - interval '7 days' LIMIT 100 FOR UPDATE SKIP LOCKED)`)
		return err
	})
}

// replay menjawab dari balasan tersimpan. false = kunci belum pernah dipakai.
func (s *Service) replay(w http.ResponseWriter, r *http.Request, cl auth.Claims, q *idemReq) (bool, error) {
	var hash, resp []byte
	var status *int
	for try := 0; ; try++ {
		err := db.WithCompany(r.Context(), s.pool, cl.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(r.Context(), `SELECT request_hash, status, response FROM idempotency_keys WHERE account_id=$1 AND key=$2`, cl.Account, q.key).Scan(&hash, &status, &resp)
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if !bytes.Equal(hash, q.hash) {
			write(w, http.StatusUnprocessableEntity, map[string]string{"error": "IDEMPOTENCY_KEY_REUSED"})
			return true, nil
		}
		if status != nil {
			break
		}
		if try == 10 { // permintaan pertama sudah tersimpan tetapi balasannya hilang (server mati di antaranya)
			write(w, http.StatusConflict, map[string]string{"error": "IDEMPOTENCY_PENDING"})
			return true, nil
		}
		select {
		case <-r.Context().Done():
			return false, r.Context().Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	w.Header().Set("Idempotency-Replayed", "true")
	w.Header().Set("Cache-Control", "no-store")
	if len(resp) > 0 {
		w.Header().Set("Content-Type", "application/json")
	}
	w.WriteHeader(*status)
	_, _ = w.Write(resp)
	return true, nil
}
