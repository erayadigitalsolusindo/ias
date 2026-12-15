package ledger

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W36 (FR-EQ-03): pinjaman pembiayaan = hutang dengan jadwal angsuran, bukan modal.
// Pencairan dan tiap angsuran langsung jadi jurnal terposting. Pinjaman pemilik juga masuk sub-ledger ekuitas
// (equity_entries) supaya akun Utang kepada Pemilik tetap sama dengan Σ sub-ledger (FR-EQ-07).
// Akun bawaan: 2106 (pinjaman pemilik) atau 2107 (lainnya) sebagai utang, 8101 sebagai beban bunga.

type LoanInput struct {
	Kind          string     `json:"kind"` // shareholder | bank | other
	Lender        string     `json:"lender"`
	ShareholderID *uuid.UUID `json:"shareholder_id"`
	Principal     Money      `json:"principal"`
	RateBP        int        `json:"rate_bp"` // bunga tahunan, 1 = 0,01%
	TermMonths    int        `json:"term_months"`
	StartDate     string     `json:"start_date"`
	Schedule      string     `json:"schedule"` // annuity | flat
	CashAccountID uuid.UUID  `json:"cash_account_id"`
}

type LoanInstallment struct {
	Seq       int    `json:"seq"`
	Due       string `json:"due"`
	Principal Money  `json:"principal"`
	Interest  Money  `json:"interest"`
	Total     Money  `json:"total"`
	Balance   Money  `json:"balance"` // sisa pokok sesudah angsuran
	PaidOn    string `json:"paid_on"` // kosong = belum dibayar
}

type Loan struct {
	ID            uuid.UUID  `json:"id"`
	Number        string     `json:"number"`
	Kind          string     `json:"kind"`
	Lender        string     `json:"lender"`
	ShareholderID *uuid.UUID `json:"shareholder_id"`
	Principal     Money      `json:"principal"`
	RateBP        int        `json:"rate_bp"`
	TermMonths    int        `json:"term_months"`
	StartDate     string     `json:"start_date"`
	Schedule      string     `json:"schedule"`
	Paid          int        `json:"paid"`        // jumlah angsuran terbayar
	Outstanding   Money      `json:"outstanding"` // sisa pokok
}

// clampMonth menambah bulan tanpa meluap (31 Jan + 1 bulan = 28/29 Feb).
func clampMonth(d time.Time, n int) time.Time {
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(d.Day(), last), 0, 0, 0, 0, time.UTC)
}

// loanSchedule: angsuran bulanan (sen). Anuitas = cicilan tetap; flat = bunga tetap atas pokok awal.
// Sisa pembulatan masuk angsuran terakhir sehingga Σ pokok = pokok pinjaman dan saldo akhir 0.
func loanSchedule(principal Money, rateBP, term int, kind string, start time.Time) []LoanInstallment {
	out := make([]LoanInstallment, term)
	bal := principal
	r := float64(rateBP) / 120000
	var pmt Money
	if kind == "annuity" && rateBP > 0 {
		pmt = Money(math.Round(float64(principal) * r / (1 - math.Pow(1+r, -float64(term)))))
	}
	for k := range out {
		var interest, prin Money
		switch {
		case kind == "flat":
			interest = muldiv(120000, int64(principal), int64(rateBP))
			prin = principal / Money(term)
		case rateBP == 0:
			prin = principal / Money(term)
		default:
			interest = muldiv(120000, int64(bal), int64(rateBP))
			prin = pmt - interest
		}
		if k == term-1 || prin > bal {
			prin = bal
		}
		bal -= prin
		out[k] = LoanInstallment{Seq: k + 1, Due: clampMonth(start, k+1).Format("2006-01-02"), Principal: prin, Interest: interest, Total: prin + interest, Balance: bal}
	}
	return out
}

func (in *LoanInput) normalize() (time.Time, error) {
	d, err := parseDate(in.StartDate)
	in.Lender = strings.TrimSpace(in.Lender)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || in.Lender == "" || len(in.Lender) > 150 ||
		in.Kind != "shareholder" && in.Kind != "bank" && in.Kind != "other" ||
		(in.Kind == "shareholder") != (in.ShareholderID != nil) ||
		in.Principal <= 0 || in.Principal > Money(maxMoney) || in.RateBP < 0 || in.RateBP > 10000 ||
		in.TermMonths < 1 || in.TermMonths > 600 || in.Schedule != "annuity" && in.Schedule != "flat" || in.CashAccountID == uuid.Nil {
		return d, ErrInvalid
	}
	return d, nil
}

func (s *Service) CreateLoan(ctx context.Context, cl auth.Claims, in LoanInput) (id uuid.UUID, err error) {
	d, err := in.normalize()
	if err != nil {
		return uuid.Nil, err
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		if in.ShareholderID != nil {
			var active bool
			if err := tx.QueryRow(ctx, `SELECT active FROM shareholders WHERE id=$1`, in.ShareholderID).Scan(&active); errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			} else if err != nil {
				return err
			} else if !active {
				return ErrInvalid
			}
		}
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		code, name := "2107", "Utang Pembiayaan"
		if in.Kind == "shareholder" {
			code, name = "2106", "Utang kepada Pemilik"
		}
		liab, err := ensureAccount(ctx, tx, cl, code, name, "liability", "2000")
		if err != nil {
			return err
		}
		intr, err := ensureAccount(ctx, tx, cl, "8101", "Beban Bunga & Administrasi Bank", "other_expense", "8000")
		if err != nil {
			return err
		}
		num, err := nextNumber(ctx, tx, cl.Company, "financing_loan", d.Year())
		if err != nil {
			return err
		}
		jid, err := payrollDraft(ctx, tx, cl, d, "Pencairan pinjaman "+num+" "+in.Lender,
			[]Line{{AccountID: in.CashAccountID, Debit: in.Principal}, {AccountID: liab, Credit: in.Principal}})
		if err != nil {
			return err
		}
		if _, err := postDraft(ctx, tx, cl, jid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO financing_loans (id, company_id, number, kind, lender, shareholder_id, principal, rate_bp, term_months, start_date, schedule,
			liability_account_id, interest_account_id, disburse_journal_id, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7::bigint/100.0,$8,$9,$10,$11,$12,$13,$14,$15)`,
			id, cl.Company, num, in.Kind, in.Lender, in.ShareholderID, int64(in.Principal), in.RateBP, in.TermMonths, d, in.Schedule, liab, intr, jid, cl.Account); err != nil {
			return err
		}
		if in.ShareholderID != nil {
			if _, err := tx.Exec(ctx, `INSERT INTO equity_entries (company_id, shareholder_id, kind, entry_date, amount, journal_id) VALUES ($1,$2,'loan_in',$3,$4::bigint/100.0,$5)`,
				cl.Company, in.ShareholderID, d, int64(in.Principal), jid); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "loan.create", "financing_loan", id.String(), map[string]any{"number": num, "principal": in.Principal.String()})
	})
	return
}

const loanSelect = `SELECT l.id, l.number, l.kind, l.lender, l.shareholder_id, (l.principal*100)::bigint, l.rate_bp, l.term_months, to_char(l.start_date,'YYYY-MM-DD'), l.schedule,
	(SELECT count(*) FROM financing_payments p WHERE p.loan_id=l.id),
	(l.principal*100)::bigint - COALESCE((SELECT sum((p.principal*100)::bigint) FROM financing_payments p WHERE p.loan_id=l.id), 0)::bigint
	FROM financing_loans l`

func scanLoan(r pgx.Row) (v Loan, err error) {
	err = r.Scan(&v.ID, &v.Number, &v.Kind, &v.Lender, &v.ShareholderID, &v.Principal, &v.RateBP, &v.TermMonths, &v.StartDate, &v.Schedule, &v.Paid, &v.Outstanding)
	return
}

func (s *Service) Loans(ctx context.Context, cl auth.Claims) (out []Loan, err error) {
	out = []Loan{}
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, loanSelect+` ORDER BY l.number`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (Loan, error) { return scanLoan(r) })
		return err
	})
	if out == nil {
		out = []Loan{}
	}
	return
}

func loanSchedule2(ctx context.Context, tx pgx.Tx, id uuid.UUID, lock bool) (Loan, []LoanInstallment, error) {
	q := loanSelect + ` WHERE l.id=$1`
	if lock {
		q += ` FOR UPDATE OF l`
	}
	lo, err := scanLoan(tx.QueryRow(ctx, q, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return lo, nil, ErrNotFound
	} else if err != nil {
		return lo, nil, err
	}
	start, _ := parseDate(lo.StartDate)
	sch := loanSchedule(lo.Principal, lo.RateBP, lo.TermMonths, lo.Schedule, start)
	rows, err := tx.Query(ctx, `SELECT seq, to_char(paid_on,'YYYY-MM-DD') FROM financing_payments WHERE loan_id=$1`, id)
	if err != nil {
		return lo, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var seq int
		var on string
		if err := rows.Scan(&seq, &on); err != nil {
			return lo, nil, err
		}
		if seq >= 1 && seq <= len(sch) {
			sch[seq-1].PaidOn = on
		}
	}
	return lo, sch, rows.Err()
}

func (s *Service) LoanSchedule(ctx context.Context, cl auth.Claims, id uuid.UUID) (lo Loan, sch []LoanInstallment, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) (err error) {
		lo, sch, err = loanSchedule2(ctx, tx, id, false)
		return
	})
	return
}

// PayLoan membayar angsuran berikutnya (urut) dari kas/bank pada tanggal yang diberikan.
func (s *Service) PayLoan(ctx context.Context, cl auth.Claims, id uuid.UUID, date string, cash uuid.UUID) (number string, err error) {
	d, derr := parseDate(date)
	if derr != nil || d.Year() < 2000 || d.Year() > 2100 || cash == uuid.Nil {
		return "", ErrInvalid
	}
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		lo, sch, err := loanSchedule2(ctx, tx, id, true)
		if err != nil {
			return err
		}
		if lo.Paid >= len(sch) {
			return ErrLoanSettled
		}
		if start, _ := parseDate(lo.StartDate); d.Before(start) {
			return ErrInvalid
		}
		if err := cashAccountOK(ctx, tx, cash); err != nil {
			return err
		}
		var liab, intr uuid.UUID
		var jDisb uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT liability_account_id, interest_account_id, disburse_journal_id FROM financing_loans WHERE id=$1`, id).Scan(&liab, &intr, &jDisb); err != nil {
			return err
		}
		in := sch[lo.Paid]
		lines := []Line{{AccountID: liab, Debit: in.Principal}, {AccountID: cash, Credit: in.Total}}
		if in.Interest > 0 {
			lines = append(lines, Line{AccountID: intr, Debit: in.Interest})
		}
		if in.Principal == 0 { // pokok 0 (hanya bunga) tidak boleh punya baris nol
			lines = lines[1:]
		}
		jid, err := payrollDraft(ctx, tx, cl, d, "Angsuran "+lo.Number+" ke-"+itoa(in.Seq), lines)
		if err != nil {
			return err
		}
		if number, err = postDraft(ctx, tx, cl, jid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO financing_payments (company_id, loan_id, seq, paid_on, principal, interest, journal_id) VALUES ($1,$2,$3,$4,$5::bigint/100.0,$6::bigint/100.0,$7)`,
			cl.Company, id, in.Seq, d, int64(in.Principal), int64(in.Interest), jid); err != nil {
			return err
		}
		if lo.ShareholderID != nil && in.Principal > 0 {
			if _, err := tx.Exec(ctx, `INSERT INTO equity_entries (company_id, shareholder_id, kind, entry_date, amount, journal_id) VALUES ($1,$2,'loan_repay',$3,$4::bigint/100.0,$5)`,
				cl.Company, lo.ShareholderID, d, int64(in.Principal), jid); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "loan.pay", "financing_loan", id.String(), map[string]any{"seq": in.Seq, "journal": number})
	})
	return
}
