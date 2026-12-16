package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxPage = 500

const allRows = -1 // Limit: tanpa batas, hanya untuk kontrak lama API publik (lihat masterPage)

// Page: paginasi keyset daftar. Cursor, Limit, dan Q masukan (kosong = halaman pertama, 500 baris, tanpa pencarian); Next hasilnya (kosong = habis).
type Page struct {
	Cursor string
	Limit  int
	Q      string // semua katanya harus ada di kolom pencarian daftar itu
	Next   string
}

func pageOf(r *http.Request) *Page {
	return &Page{Cursor: r.URL.Query().Get("cursor"), Limit: qInt(r, "limit"), Q: r.URL.Query().Get("q")}
}

// masterPage: /api/v1 sejak awal mengembalikan seluruh data master. Pemanggil lama yang tidak mengirim limit atau cursor
// tidak boleh diam-diam menerima sebagian.
func masterPage(r *http.Request) *Page {
	pg := pageOf(r)
	if strings.HasPrefix(r.URL.Path, "/api/v1/") && pg.Cursor == "" && pg.Limit == 0 {
		pg.Limit = allRows
	}
	return pg
}

func (p *Page) size(most int) int {
	if p.Limit < 1 || p.Limit > most {
		return most
	}
	return p.Limit
}

// listPage menjalankan sql (harus berakhir di klausa WHERE) untuk satu halaman. order = tiga kolom urut dipisah koma,
// yang ketiga id supaya urutannya pasti; key mengambil nilai yang sama dari barisnya. Cursor = "k1|id|k2".
// search = kolom yang dicari Page.Q. shortcut: pencarian memindai daftar perusahaan itu, pakai pg_trgm bila terasa lambat.
func listPage[T any](ctx context.Context, tx pgx.Tx, pg *Page, sql, order, search string, desc bool, args []any,
	scan pgx.RowToFunc[T], key func(T) (k1, k2 string, id uuid.UUID)) ([]T, error) {
	cmp, dir := ">", ""
	if desc {
		cmp, dir = "<", " DESC"
	}
	if len(pg.Q) > 200 {
		return nil, ErrInvalid
	}
	if pg.Q != "" {
		args = append(args, strings.Fields(strings.ToLower(pg.Q)))
		sql += fmt.Sprintf(" AND NOT EXISTS (SELECT 1 FROM unnest($%d::text[]) w WHERE strpos(lower(concat_ws(' ', %s)), w) = 0)", len(args), search)
	}
	if pg.Cursor != "" {
		p := strings.SplitN(pg.Cursor, "|", 3)
		if len(p) != 3 {
			return nil, ErrInvalid
		}
		id, err := uuid.Parse(p[1])
		k1, e := url.QueryUnescape(p[0])
		if err != nil || e != nil {
			return nil, ErrInvalid
		}
		n := len(args)
		sql += fmt.Sprintf(" AND (%s) %s ($%d, $%d, $%d)", order, cmp, n+1, n+2, n+3)
		args = append(args, k1, p[2], id)
	}
	limit := pg.size(maxPage)
	sql += " ORDER BY " + strings.ReplaceAll(order, ",", dir+",") + dir
	if pg.Limit != allRows {
		args = append(args, limit+1)
		sql += fmt.Sprintf(" LIMIT $%d", len(args))
	}
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, scan)
	if pe := (*pgconn.PgError)(nil); pg.Cursor != "" && errors.As(err, &pe) && strings.HasPrefix(pe.Code, "22") {
		return nil, ErrInvalid // tanggal di cursor bukan tanggal
	}
	if err != nil {
		return nil, err
	}
	if pg.Limit != allRows && len(out) > limit {
		out = out[:limit]
		k1, k2, id := key(out[limit-1])
		pg.Next = url.QueryEscape(k1) + "|" + id.String() + "|" + k2
	}
	return out, nil
}
