package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Susunan laporan keuangan: kelompok akun serta pemisahan lancar/tidak lancar pada neraca.

type acctGroup struct {
	ID         uuid.UUID
	Code, Name string
}

// accountGroups memetakan akun ke kelompoknya = leluhur tepat di bawah akun induk teratas (mis. 1101 Kas → 1100 Kas & Bank).
// Akun yang langsung di bawah induk teratas tidak punya kelompok.
func accountGroups(ctx context.Context, tx pgx.Tx) (map[uuid.UUID]acctGroup, error) {
	rows, err := tx.Query(ctx, `WITH RECURSIVE t AS (
			SELECT id, id AS g, 0 AS depth FROM gl_accounts WHERE parent_id IS NULL
			UNION ALL
			SELECT a.id, CASE WHEN t.depth = 0 THEN a.id ELSE t.g END, t.depth + 1 FROM gl_accounts a JOIN t ON a.parent_id = t.id)
		SELECT t.id, g.id, g.code, g.name FROM t JOIN gl_accounts g ON g.id = t.g WHERE t.g <> t.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]acctGroup{}
	for rows.Next() {
		var id uuid.UUID
		var g acctGroup
		if err := rows.Scan(&id, &g.ID, &g.Code, &g.Name); err != nil {
			return nil, err
		}
		out[id] = g
	}
	return out, rows.Err()
}

// splitTerms mengisi Noncurrent tiap baris. Aset tidak lancar = akun aset tetap dan seluruh kelompoknya
// (termasuk akumulasi penyusutan). Kewajiban jangka panjang = pokok pinjaman pembiayaan yang belum dibayar
// dan jatuh tempo lebih dari 12 bulan sesudah tanggal neraca. Selain itu, akun berpenanda noncurrent (sendiri
// atau lewat induknya) seluruhnya tidak lancar; akun yang punya jadwal pinjaman tetap mengikuti jadwalnya.
func splitTerms(ctx context.Context, tx pgx.Tx, asOf time.Time, groups map[uuid.UUID]acctGroup, assets, liabs []BalanceRow) error {
	marked, longAsset, err := longTerm(ctx, tx, groups)
	if err != nil {
		return err
	}
	for i := range assets {
		if r := &assets[i]; longAsset(r.AccountID) {
			r.Noncurrent = r.Amount
		}
	}

	type loan struct {
		Account   uuid.UUID
		Principal Money
		RateBP    int
		Term      int
		Schedule  string
		Start     time.Time
		Paid      int
	}
	rows, err := tx.Query(ctx, `SELECT l.liability_account_id, (l.principal*100)::bigint, l.rate_bp, l.term_months, l.schedule, l.start_date,
		(SELECT count(*) FROM financing_payments p WHERE p.loan_id = l.id AND p.paid_on <= $1)::int
		FROM financing_loans l WHERE l.start_date <= $1`, asOf)
	if err != nil {
		return err
	}
	loans, err := pgx.CollectRows(rows, pgx.RowToStructByPos[loan])
	if err != nil {
		return err
	}
	limit := clampMonth(asOf, 12).Format("2006-01-02")
	long := map[uuid.UUID]Money{}
	for _, l := range loans {
		long[l.Account] += 0 // menandai akun ini punya jadwal
		for _, in := range loanSchedule(l.Principal, l.RateBP, l.Term, l.Schedule, l.Start) {
			if in.Seq > l.Paid && in.Due > limit {
				long[l.Account] += in.Principal
			}
		}
	}
	for i := range liabs {
		r := &liabs[i]
		if _, scheduled := long[r.AccountID]; !scheduled {
			if marked[r.AccountID] {
				r.Noncurrent = r.Amount
			}
			continue
		}
		r.Noncurrent = max(0, min(r.Amount, long[r.AccountID])) // tidak pernah melebihi saldo buku besar
	}
	return nil
}

// longTerm mengembalikan akun berpenanda noncurrent (sendiri atau lewat induknya) dan pemeriksa aset tidak lancar:
// akun aset tetap, seluruh kelompoknya, atau akun berpenanda. Dipakai neraca dan arus kas, supaya keduanya sejalan.
func longTerm(ctx context.Context, tx pgx.Tx, groups map[uuid.UUID]acctGroup) (marked map[uuid.UUID]bool, longAsset func(uuid.UUID) bool, err error) {
	fixed, err := accountSet(ctx, tx, `SELECT id FROM gl_accounts WHERE subledger = 'fixed_asset'
		UNION SELECT asset_account_id FROM asset_settings UNION SELECT accum_account_id FROM asset_settings`)
	if err != nil {
		return nil, nil, err
	}
	for id := range fixed {
		if g, ok := groups[id]; ok {
			fixed[g.ID] = true
		}
	}
	marked, err = accountSet(ctx, tx, `WITH RECURSIVE t AS (
		SELECT id FROM gl_accounts WHERE noncurrent UNION SELECT a.id FROM gl_accounts a JOIN t ON a.parent_id = t.id) SELECT id FROM t`)
	return marked, func(id uuid.UUID) bool {
		g, ok := groups[id]
		return marked[id] || fixed[id] || ok && fixed[g.ID]
	}, err
}

func accountSet(ctx context.Context, tx pgx.Tx, sql string) (map[uuid.UUID]bool, error) {
	rows, err := tx.Query(ctx, sql)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, err
}
