package ledger

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W36: anggaran per akun laba rugi per bulan, dan laporan anggaran vs realisasi.
// Angka anggaran dan realisasi bertanda alami: pendapatan = kredit − debit, biaya/HPP = debit − kredit.

const pnlClasses = `('revenue','cogs','expense','other_revenue','other_expense')`

func isRevenueClass(c string) bool { return c == "revenue" || c == "other_revenue" }

type BudgetRowIn struct {
	AccountID uuid.UUID `json:"account_id"`
	Months    []Money   `json:"months"` // 12 angka, Jan..Des
}

type BudgetRow struct {
	BudgetRowIn
	Code  string `json:"code"`
	Name  string `json:"name"`
	Class string `json:"class"`
}

func budgetYear(y int) error {
	if y < 2000 || y > 2100 {
		return ErrInvalid
	}
	return nil
}

func (s *Service) Budget(ctx context.Context, cl auth.Claims, year int) (out []BudgetRow, err error) {
	if err = budgetYear(year); err != nil {
		return
	}
	out = []BudgetRow{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class, b.month, (b.amount*100)::bigint
			FROM budget_lines b JOIN gl_accounts a ON a.id = b.account_id WHERE b.year = $1 ORDER BY a.code, b.month`, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		idx := map[uuid.UUID]int{}
		for rows.Next() {
			var r BudgetRow
			var m int
			var amt int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &r.Class, &m, &amt); err != nil {
				return err
			}
			i, ok := idx[r.AccountID]
			if !ok {
				r.Months = make([]Money, 12)
				out = append(out, r)
				i = len(out) - 1
				idx[r.AccountID] = i
			}
			out[i].Months[m-1] = Money(amt)
		}
		return rows.Err()
	})
	return
}

// SaveBudget mengganti seluruh anggaran satu tahun. Akun harus akun laba rugi (bukan grup); angka ≥ 0.
func (s *Service) SaveBudget(ctx context.Context, cl auth.Claims, year int, rows []BudgetRowIn) error {
	if err := budgetYear(year); err != nil || len(rows) > 2000 {
		return ErrInvalid
	}
	seen := map[uuid.UUID]bool{}
	for _, r := range rows {
		if r.AccountID == uuid.Nil || seen[r.AccountID] || len(r.Months) != 12 {
			return ErrInvalid
		}
		seen[r.AccountID] = true
		for _, m := range r.Months {
			if m < 0 || m > Money(maxMoney) {
				return ErrInvalid
			}
		}
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		ids := make([]uuid.UUID, 0, len(rows))
		for _, r := range rows {
			ids = append(ids, r.AccountID)
		}
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM gl_accounts WHERE id = ANY($1) AND NOT is_group AND class IN `+pnlClasses, ids).Scan(&n); err != nil {
			return err
		}
		if n != len(ids) {
			return ErrAccountInvalid
		}
		if _, err := tx.Exec(ctx, `DELETE FROM budget_lines WHERE year = $1`, year); err != nil {
			return err
		}
		for _, r := range rows {
			for m, v := range r.Months {
				if v == 0 {
					continue
				}
				if _, err := tx.Exec(ctx, `INSERT INTO budget_lines (company_id, year, account_id, month, amount) VALUES ($1,$2,$3,$4,$5::bigint/100.0)`,
					cl.Company, year, r.AccountID, m+1, int64(v)); err != nil {
					return err
				}
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "budget.save", "budget", itoa(year), map[string]any{"accounts": len(rows)})
	})
}

type BudgetVarianceRow struct {
	AccountID  uuid.UUID `json:"account_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Class      string    `json:"class"`
	Budget     Money     `json:"budget"` // Jan sampai bulan `through`
	Actual     Money     `json:"actual"`
	Variance   Money     `json:"variance"` // realisasi − anggaran
	AnnualBudg Money     `json:"annual_budget"`
}

type BudgetVariance struct {
	Year         int                 `json:"year"`
	Through      int                 `json:"through"`
	Rows         []BudgetVarianceRow `json:"rows"`
	BudgetProfit Money               `json:"budget_profit"` // pendapatan − biaya
	ActualProfit Money               `json:"actual_profit"`
}

func (s *Service) BudgetVariance(ctx context.Context, cl auth.Claims, year, through int) (out BudgetVariance, err error) {
	if err = budgetYear(year); err != nil || through < 1 || through > 12 {
		return out, ErrInvalid
	}
	out = BudgetVariance{Year: year, Through: through, Rows: []BudgetVarianceRow{}}
	from := time.Date(year, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year, time.Month(through)+1, 0, 0, 0, 0, 0, time.UTC)
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class,
			COALESCE((SELECT sum((b.amount*100)::bigint) FROM budget_lines b WHERE b.account_id = a.id AND b.year = $1 AND b.month <= $4), 0)::bigint,
			COALESCE((SELECT sum((b.amount*100)::bigint) FROM budget_lines b WHERE b.account_id = a.id AND b.year = $1), 0)::bigint,
			COALESCE((SELECT sum(CASE WHEN a.class IN ('revenue','other_revenue') THEN ((l.credit-l.debit)*100)::bigint ELSE ((l.debit-l.credit)*100)::bigint END)
				FROM journal_lines l JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date BETWEEN $2 AND $3
				AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals x WHERE x.id = j.reverses_id AND x.kind = 'closing')
				WHERE l.account_id = a.id), 0)::bigint
			FROM gl_accounts a WHERE NOT a.is_group AND a.class IN `+pnlClasses+` ORDER BY a.code`, year, from, to, through)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r BudgetVarianceRow
			var b, ab, ac int64
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &r.Class, &b, &ab, &ac); err != nil {
				return err
			}
			if b == 0 && ab == 0 && ac == 0 {
				continue
			}
			r.Budget, r.AnnualBudg, r.Actual = Money(b), Money(ab), Money(ac)
			r.Variance = r.Actual - r.Budget
			out.Rows = append(out.Rows, r)
			if isRevenueClass(r.Class) {
				out.BudgetProfit += r.Budget
				out.ActualProfit += r.Actual
			} else {
				out.BudgetProfit -= r.Budget
				out.ActualProfit -= r.Actual
			}
		}
		return rows.Err()
	})
	return
}
