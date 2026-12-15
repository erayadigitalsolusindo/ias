package ledger

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

type PrepaymentInput struct {
	Name             string    `json:"name"`
	Memo             string    `json:"memo"`
	StartOn          string    `json:"start_on"` // YYYY-MM-DD; amortisasi mulai bulan ini
	Months           int       `json:"months"`
	Amount           Money     `json:"amount"`
	PrepaidAccountID uuid.UUID `json:"prepaid_account_id"`
	ExpenseAccountID uuid.UUID `json:"expense_account_id"`
}

type Prepayment struct {
	ID               uuid.UUID `json:"id"`
	Name             string    `json:"name"`
	Memo             string    `json:"memo"`
	StartOn          string    `json:"start_on"`
	Months           int       `json:"months"`
	Amount           Money     `json:"amount"`
	PrepaidAccountID uuid.UUID `json:"prepaid_account_id"`
	ExpenseAccountID uuid.UUID `json:"expense_account_id"`
	Amortized        Money     `json:"amortized"` // sudah masuk jurnal (draf/posted)
	Remaining        Money     `json:"remaining"`
}

// amortSchedule: garis lurus per bulan; sisa pembulatan masuk bulan terakhir.
func amortSchedule(amount Money, months int) []Money {
	out := make([]Money, months)
	each := amount / Money(months)
	for i := range out {
		out[i] = each
	}
	out[months-1] += amount - each*Money(months)
	return out
}

func (s *Service) CreatePrepayment(ctx context.Context, cl auth.Claims, in PrepaymentInput) (id uuid.UUID, err error) {
	in.Name, in.Memo = strings.TrimSpace(in.Name), strings.TrimSpace(in.Memo)
	start, derr := parseDate(in.StartOn)
	if derr != nil || in.Name == "" || len(in.Name) > 200 || len(in.Memo) > 500 || in.Months < 1 || in.Months > 600 ||
		in.Amount <= 0 || in.Amount > Money(maxMoney) || start.Year() < 2000 || start.Year() > 2100 {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class='asset' AND NOT is_cash_bank) = 1
			AND (SELECT count(*) FROM gl_accounts WHERE id=$2 AND active AND NOT is_group AND class='expense') = 1`, in.PrepaidAccountID, in.ExpenseAccountID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrAccountInvalid
		}
		if _, err := tx.Exec(ctx, `INSERT INTO prepayments (id, company_id, name, memo, start_on, months, amount, prepaid_account_id, expense_account_id, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7::bigint/100.0,$8,$9,$10)`, id, cl.Company, in.Name, in.Memo, start, in.Months, int64(in.Amount),
			in.PrepaidAccountID, in.ExpenseAccountID, cl.Account); err != nil {
			return err
		}
		for k, amt := range amortSchedule(in.Amount, in.Months) {
			if _, err := tx.Exec(ctx, `INSERT INTO prepayment_amort (company_id, prepayment_id, period, amount) VALUES ($1,$2,$3,$4::bigint/100.0)`,
				cl.Company, id, idxPeriod(monthIdx(start)+k), int64(amt)); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "prepayment.create", "prepayment", id.String(), map[string]any{"name": in.Name})
	})
	return
}

func (s *Service) Prepayments(ctx context.Context, cl auth.Claims) (out []Prepayment, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT p.id, p.name, p.memo, to_char(p.start_on,'YYYY-MM-DD'), p.months, (p.amount*100)::bigint, p.prepaid_account_id, p.expense_account_id,
			COALESCE((SELECT (sum(a.amount)*100)::bigint FROM prepayment_amort a WHERE a.prepayment_id=p.id AND a.journal_id IS NOT NULL), 0)
			FROM prepayments p ORDER BY p.start_on, p.created_at`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (p Prepayment, err error) {
			err = r.Scan(&p.ID, &p.Name, &p.Memo, &p.StartOn, &p.Months, &p.Amount, &p.PrepaidAccountID, &p.ExpenseAccountID, &p.Amortized)
			p.Remaining = p.Amount - p.Amortized
			return
		})
		return err
	})
	if out == nil {
		out = []Prepayment{}
	}
	return
}

// DeletePrepayment: hanya selama belum ada baris amortisasi yang masuk jurnal.
func (s *Service) DeletePrepayment(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		var name string
		var used bool
		if err := tx.QueryRow(ctx, `SELECT name, EXISTS (SELECT 1 FROM prepayment_amort WHERE prepayment_id=$1 AND journal_id IS NOT NULL)
			FROM prepayments WHERE id=$1 FOR UPDATE`, id).Scan(&name, &used); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if used {
			return ErrInUse
		}
		if _, err := tx.Exec(ctx, `DELETE FROM prepayments WHERE id=$1`, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "prepayment.delete", "prepayment", id.String(), map[string]any{"name": name})
	})
}

// RunAmortization membuat satu jurnal draf per masa (sampai `through`, YYYY-MM) untuk baris amortisasi yang belum dijurnal.
// Mengulang tidak menggandakan: baris yang sudah punya jurnal dilewati.
func (s *Service) RunAmortization(ctx context.Context, cl auth.Claims, through string) (periods []string, err error) {
	thr, err := periodIdx(through)
	if err != nil || thr > monthIdx(time.Now())+12 {
		return nil, ErrInvalid
	}
	periods = []string{}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.prepayment_id, a.period, (a.amount*100)::bigint, p.prepaid_account_id, p.expense_account_id
			FROM prepayment_amort a JOIN prepayments p ON p.id=a.prepayment_id
			WHERE a.journal_id IS NULL AND a.period <= $1 AND a.amount > 0 ORDER BY a.period FOR UPDATE OF a`, through)
		if err != nil {
			return err
		}
		type row struct {
			pre             uuid.UUID
			period          string
			amt             Money
			prepaid, expens uuid.UUID
		}
		recs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v row, err error) {
			err = r.Scan(&v.pre, &v.period, &v.amt, &v.prepaid, &v.expens)
			return
		})
		if err != nil {
			return err
		}
		by := map[string][]row{}
		for _, r := range recs {
			by[r.period] = append(by[r.period], r)
		}
		for p := range by {
			periods = append(periods, p)
		}
		sort.Strings(periods)
		for _, p := range periods {
			end, _ := periodEndDate(p)
			if err := assertPeriodOpen(ctx, tx, end); err != nil {
				return err
			}
			debit, credit := map[uuid.UUID]Money{}, map[uuid.UUID]Money{}
			for _, r := range by[p] {
				debit[r.expens] += r.amt
				credit[r.prepaid] += r.amt
			}
			var lines []Line
			for _, a := range sortedKeys(debit) {
				lines = append(lines, Line{AccountID: a, Debit: debit[a]})
			}
			for _, a := range sortedKeys(credit) {
				lines = append(lines, Line{AccountID: a, Credit: credit[a]})
			}
			jid, err := payrollDraft(ctx, tx, cl, end, "Amortisasi sewa dibayar di muka "+p, lines)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE prepayment_amort SET journal_id=$1 WHERE journal_id IS NULL AND period=$2 AND prepayment_id = ANY($3)`,
				jid, p, preIDs(by[p], func(r row) uuid.UUID { return r.pre })); err != nil {
				return err
			}
		}
		if len(periods) == 0 {
			return nil
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "prepayment.amortize", "prepayment_run", through, map[string]any{"periods": len(periods)})
	})
	return
}

func sortedKeys(m map[uuid.UUID]Money) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].String() < out[j].String() })
	return out
}

func preIDs[T any](l []T, f func(T) uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, len(l))
	for i, x := range l {
		out[i] = f(x)
	}
	return out
}
