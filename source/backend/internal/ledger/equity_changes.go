package ledger

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
)

// W36 (FR-EQ-04): laporan perubahan ekuitas. Per akun ekuitas (kredit − debit) + satu baris laba/rugi yang belum ditutup,
// jadi Σ saldo akhir = total ekuitas di neraca pada tanggal akhir. Plus rincian per pemegang saham dari sub-ledger.

type EquityChangeRow struct {
	Code     string `json:"code"` // kosong = baris laba/rugi berjalan
	Name     string `json:"name"`
	Opening  Money  `json:"opening"`
	Movement Money  `json:"movement"`
	Closing  Money  `json:"closing"`
}

type ShareholderChange struct {
	ShareholderID uuid.UUID `json:"shareholder_id"`
	Name          string    `json:"name"`
	Opening       Money     `json:"opening"`   // setoran − prive − dividen sebelum `from`
	Capital       Money     `json:"capital"`   // dalam periode
	Draws         Money     `json:"draws"`     // dalam periode
	Dividends     Money     `json:"dividends"` // dalam periode
	Closing       Money     `json:"closing"`
}

type EquityChanges struct {
	From          string              `json:"from"`
	To            string              `json:"to"`
	Accounts      []EquityChangeRow   `json:"accounts"`
	TotalOpening  Money               `json:"total_opening"`
	TotalMovement Money               `json:"total_movement"`
	TotalClosing  Money               `json:"total_closing"`
	Shareholders  []ShareholderChange `json:"shareholders"`
}

func (s *Service) EquityChanges(ctx context.Context, cl auth.Claims, from, to string) (out EquityChanges, err error) {
	f, t, err := dateRange(from, to)
	if err != nil {
		return out, err
	}
	out = EquityChanges{From: from, To: to, Accounts: []EquityChangeRow{}, Shareholders: []ShareholderChange{}}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		const sums = `COALESCE(SUM(CASE WHEN j.journal_date < $1 THEN ((l.credit-l.debit)*100)::bigint END),0)::bigint,
			COALESCE(SUM(CASE WHEN j.journal_date >= $1 THEN ((l.credit-l.debit)*100)::bigint END),0)::bigint`
		rows, err := tx.Query(ctx, `SELECT a.code, a.name, `+sums+`
			FROM gl_accounts a JOIN journal_lines l ON l.account_id = a.id
			JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= $2
			WHERE NOT a.is_group AND a.class = 'equity' AND a.sys_key IS DISTINCT FROM 'current_earnings' GROUP BY a.id ORDER BY a.code`, f, t)
		if err != nil {
			return err
		}
		out.Accounts, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v EquityChangeRow, err error) {
			err = r.Scan(&v.Code, &v.Name, &v.Opening, &v.Movement)
			return
		})
		if err != nil {
			return err
		}
		pl := EquityChangeRow{}
		if err := tx.QueryRow(ctx, `SELECT `+sums+` FROM journal_lines l JOIN gl_accounts a ON a.id = l.account_id
			JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= $2
			WHERE `+earningsAccounts, f, t).Scan(&pl.Opening, &pl.Movement); err != nil {
			return err
		}
		out.Accounts = append(out.Accounts, pl)
		for i := range out.Accounts {
			r := &out.Accounts[i]
			if r.Code == "" {
				r.Name = "" // diterjemahkan di UI
			}
			r.Closing = r.Opening + r.Movement
			out.TotalOpening += r.Opening
			out.TotalMovement += r.Movement
			out.TotalClosing += r.Closing
		}
		// Entri yang jurnalnya sudah dibalik tidak dihitung (aturan yang sama dengan EquityLedger).
		srows, err := tx.Query(ctx, `SELECT h.id, h.name,
			COALESCE(SUM(CASE WHEN e.entry_date < $1 THEN (CASE e.kind WHEN 'capital' THEN 1 WHEN 'draw' THEN -1 WHEN 'dividend' THEN -1 ELSE 0 END) * (e.amount*100)::bigint END),0)::bigint,
			COALESCE(SUM(CASE WHEN e.entry_date >= $1 AND e.kind='capital'  THEN (e.amount*100)::bigint END),0)::bigint,
			COALESCE(SUM(CASE WHEN e.entry_date >= $1 AND e.kind='draw'     THEN (e.amount*100)::bigint END),0)::bigint,
			COALESCE(SUM(CASE WHEN e.entry_date >= $1 AND e.kind='dividend' THEN (e.amount*100)::bigint END),0)::bigint
			FROM shareholders h LEFT JOIN equity_entries e ON e.shareholder_id = h.id AND e.entry_date <= $2
				AND NOT EXISTS (SELECT 1 FROM journals r WHERE r.reverses_id = e.journal_id)
			GROUP BY h.id ORDER BY h.name`, f, t)
		if err != nil {
			return err
		}
		out.Shareholders, err = pgx.CollectRows(srows, func(r pgx.CollectableRow) (v ShareholderChange, err error) {
			if err = r.Scan(&v.ShareholderID, &v.Name, &v.Opening, &v.Capital, &v.Draws, &v.Dividends); err == nil {
				v.Closing = v.Opening + v.Capital - v.Draws - v.Dividends
			}
			return
		})
		return err
	})
	if out.Shareholders == nil {
		out.Shareholders = []ShareholderChange{}
	}
	return
}
