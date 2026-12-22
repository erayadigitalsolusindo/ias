// Package brand: nama aplikasi untuk email dan MFA, serta pemeriksaan gambar merek. Pengaturannya di panel operator (operator/brand.go).
package brand

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultName = "Intelligent Accounting System"

// Custom: nama yang diisi operator, "" bila belum diisi. Tidak pernah gagal: email tetap harus terkirim walau merek tidak terbaca.
func Custom(ctx context.Context, pool *pgxpool.Pool) (n string) {
	if err := pool.QueryRow(ctx, `SELECT name FROM app_brand`).Scan(&n); err != nil {
		slog.Error("brand name", "err", err)
	}
	return n
}

func Name(ctx context.Context, pool *pgxpool.Pool) string {
	if n := Custom(ctx, pool); n != "" {
		return n
	}
	return DefaultName
}

// ValidImage: format ("png"/"jpeg"), sisi, dan ukuran berkas harus sesuai, dan isinya benar-benar bisa didekode.
func ValidImage(b []byte, format string, maxPx, maxBytes int) bool {
	if len(b) > maxBytes {
		return false
	}
	// Ukuran dibaca dari header dulu: gambar raksasa ditolak sebelum didekode.
	c, f, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || f != format || c.Width > maxPx || c.Height > maxPx {
		return false
	}
	_, _, err = image.Decode(bytes.NewReader(b))
	return err == nil
}
