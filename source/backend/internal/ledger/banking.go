package ledger

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Kas/bank (W7): penerimaan, pengeluaran, transfer antar akun kas/bank.
// Semua menghasilkan jurnal posted lewat aturan posting yang sama (nomor, periode, saldo sama).
// Akun kas/bank boleh bermata uang valas (FR-FX-07): jurnal tetap rupiah, nilai valas disimpan
// di bank_fx_entries.

type CashAccount struct {
	ID       uuid.UUID `json:"id"`
	Code     string    `json:"code"`
	Name     string    `json:"name"`
	Currency string    `json:"currency"` // IDR atau kode valas
	Balance  Money     `json:"balance"`  // debit - kredit akun kas/bank
}

type BankEntryInput struct {
	Date          string    `json:"date"`
	Memo          string    `json:"memo"`
	Amount        Money     `json:"amount"`   // rupiah; untuk akun valas dihitung dari AmountForeign × kurs
	Currency      string    `json:"currency"` // kosong = mata uang akun
	AmountForeign Money     `json:"amount_foreign"`
	FXRate        string    `json:"fx_rate"` // kosong = kurs tabel tanggal itu
	CashAccountID uuid.UUID `json:"cash_account_id"`
	AccountID     uuid.UUID `json:"account_id"` // akun lawan
}

type TransferInput struct {
	Date          string    `json:"date"`
	Memo          string    `json:"memo"`
	Amount        Money     `json:"amount"`
	Currency      string    `json:"currency"`
	AmountForeign Money     `json:"amount_foreign"`
	FXRate        string    `json:"fx_rate"`
	FromAccountID uuid.UUID `json:"from_account_id"`
	ToAccountID   uuid.UUID `json:"to_account_id"`
}

func (in *BankEntryInput) normalize() (time.Time, error) {
	d, err := parseDate(in.Date)
	in.Memo = strings.TrimSpace(in.Memo)
	if err != nil || len(in.Memo) > 500 || d.Year() < 2000 || d.Year() > 2100 ||
		in.Amount < 0 || in.Amount > Money(maxMoney) || in.AmountForeign < 0 || in.AmountForeign > Money(maxMoney) ||
		(in.Amount == 0 && in.AmountForeign == 0) ||
		in.CashAccountID == uuid.Nil || in.AccountID == uuid.Nil || in.CashAccountID == in.AccountID {
		return d, ErrInvalid
	}
	return d, nil
}

func (in *TransferInput) normalize() (time.Time, error) {
	d, err := parseDate(in.Date)
	in.Memo = strings.TrimSpace(in.Memo)
	if err != nil || len(in.Memo) > 500 || d.Year() < 2000 || d.Year() > 2100 ||
		in.Amount < 0 || in.Amount > Money(maxMoney) || in.AmountForeign < 0 || in.AmountForeign > Money(maxMoney) ||
		(in.Amount == 0 && in.AmountForeign == 0) ||
		in.FromAccountID == uuid.Nil || in.ToAccountID == uuid.Nil || in.FromAccountID == in.ToAccountID {
		return d, ErrInvalid
	}
	return d, nil
}

// CashAccounts lists active cash/bank ledger accounts with their posted balance.
func (s *Service) CashAccounts(ctx context.Context, cl auth.Claims) (out []CashAccount, err error) {
	err = s.co.Do(ctx, cl, "banking", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.currency,
			COALESCE(SUM(CASE WHEN j.status = 'posted' THEN ((l.debit - l.credit)*100)::bigint ELSE 0 END), 0)::bigint
			FROM gl_accounts a
			LEFT JOIN journal_lines l ON l.account_id = a.id
			LEFT JOIN journals j ON j.id = l.journal_id
			WHERE NOT a.is_group AND a.is_cash_bank AND a.active
			GROUP BY a.id ORDER BY a.code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (c CashAccount, err error) {
			err = r.Scan(&c.ID, &c.Code, &c.Name, &c.Currency, &c.Balance)
			return
		})
		if err != nil {
			return err
		}
		// Punya akun kas/bank aktif = langkah onboarding "bank" tuntas.
		if len(out) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE company_onboarding SET done_at = now() WHERE company_id = $1 AND step = 'bank' AND done_at IS NULL`, cl.Company); err != nil {
				return err
			}
		}
		return nil
	})
	if out == nil {
		out = []CashAccount{}
	}
	return
}

func cashAccountOK(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var cash, active, group bool
	err := tx.QueryRow(ctx, `SELECT is_cash_bank, active, is_group FROM gl_accounts WHERE id = $1`, id).Scan(&cash, &active, &group)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAccountInvalid
	}
	if err != nil {
		return err
	}
	if !cash || !active || group {
		return ErrAccountInvalid
	}
	return nil
}

func counterAccountOK(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var cash, active, group bool
	err := tx.QueryRow(ctx, `SELECT is_cash_bank, active, is_group FROM gl_accounts WHERE id = $1`, id).Scan(&cash, &active, &group)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrAccountInvalid
	}
	if err != nil {
		return err
	}
	if cash || !active || group {
		return ErrAccountInvalid // akun kas/bank lain dipakai lewat transfer
	}
	return nil
}

func accountCurrency(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	var cur string
	if err := tx.QueryRow(ctx, `SELECT currency FROM gl_accounts WHERE id = $1`, id).Scan(&cur); err != nil {
		return "", ErrAccountInvalid
	}
	return cur, nil
}

// bankFX menyamakan mata uang input dengan mata uang akun, lalu menghitung nilai rupiah.
// Akun IDR: nilai rupiah wajib diisi. Akun valas: nilai valas wajib, rupiah boleh kosong.
func bankFX(ctx context.Context, tx pgx.Tx, cl auth.Claims, cashID uuid.UUID, date, currency, fxRate string, amount, amountForeign Money) (cur, rate string, idr, foreign Money, err error) {
	acctCur, e := accountCurrency(ctx, tx, cashID)
	if e != nil {
		return "", "", 0, 0, e
	}
	cur = strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = acctCur
	}
	if cur != acctCur {
		return "", "", 0, 0, ErrFXCurrencyMismatch
	}
	if acctCur == "IDR" {
		if amount <= 0 || (amountForeign > 0 && amountForeign != amount) {
			return "", "", 0, 0, ErrInvalid
		}
		return "IDR", "1", amount, amount, nil
	}
	if amountForeign <= 0 {
		return "", "", 0, 0, ErrInvalid
	}
	dfx, err := resolveDocFX(ctx, tx, cl.Company, acctCur, date, fxRate, "")
	if err != nil {
		return "", "", 0, 0, err
	}
	idr, err = idrOf(amountForeign, dfx.Rate)
	if err != nil || (amount > 0 && amount != idr) {
		return "", "", 0, 0, ErrInvalid
	}
	return acctCur, dfx.Rate, idr, amountForeign, nil
}

// bankJournal creates a draft and posts it in the same transaction, then runs `after` with the journal id.
func (s *Service) bankJournal(ctx context.Context, cl auth.Claims, action string, d time.Time, memo string, amount Money,
	build func(context.Context, pgx.Tx) ([]Line, error), after func(context.Context, pgx.Tx, uuid.UUID) error) (number string, err error) {
	err = s.co.Do(ctx, cl, "banking", "create", func(tx pgx.Tx) error {
		lines, err := build(ctx, tx)
		if err != nil {
			return err
		}
		id := uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by) VALUES ($1,$2,$3,$4,$5)`,
			id, cl.Company, d, memo, cl.Account); err != nil {
			return err
		}
		if err := saveLines(ctx, tx, cl.Company, id, lines); err != nil {
			return err
		}
		if number, err = postDraft(ctx, tx, cl, id); err != nil {
			return err
		}
		if after != nil {
			if err := after(ctx, tx, id); err != nil {
				return err
			}
		}
		// Transaksi kas/bank pertama menuntaskan langkah onboarding "bank".
		if _, err := tx.Exec(ctx, `UPDATE company_onboarding SET done_at = now() WHERE company_id = $1 AND step = 'bank' AND done_at IS NULL`, cl.Company); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "banking."+action, "journal", number, map[string]any{"id": id, "kind": action, "amount": amount.String()})
	})
	return
}

func logBankFX(ctx context.Context, tx pgx.Tx, cl auth.Claims, jid, account uuid.UUID, d time.Time, cur, rate, kind string, foreign Money) error {
	if cur == "IDR" {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO bank_fx_entries (company_id, journal_id, account_id, entry_date, currency, amount_foreign, fx_rate, kind)
		VALUES ($1,$2,$3,$4,$5,$6::bigint/100.0,$7::numeric,$8)`, cl.Company, jid, account, d, cur, int64(foreign), rate, kind)
	return err
}

func (s *Service) Receipt(ctx context.Context, cl auth.Claims, in BankEntryInput) (string, error) {
	d, err := in.normalize()
	if err != nil {
		return "", err
	}
	memo := in.Memo
	if memo == "" {
		memo = "Penerimaan kas/bank"
	}
	var cur, rate string
	var idr, foreign Money
	return s.bankJournal(ctx, cl, "receipt", d, memo, in.Amount, func(ctx context.Context, tx pgx.Tx) ([]Line, error) {
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return nil, err
		}
		if err := counterAccountOK(ctx, tx, in.AccountID); err != nil {
			return nil, err
		}
		if cur, rate, idr, foreign, err = bankFX(ctx, tx, cl, in.CashAccountID, in.Date, in.Currency, in.FXRate, in.Amount, in.AmountForeign); err != nil {
			return nil, err
		}
		return []Line{{AccountID: in.CashAccountID, Debit: idr}, {AccountID: in.AccountID, Credit: idr}}, nil
	}, func(ctx context.Context, tx pgx.Tx, jid uuid.UUID) error {
		return logBankFX(ctx, tx, cl, jid, in.CashAccountID, d, cur, rate, "receipt", foreign)
	})
}

func (s *Service) Payment(ctx context.Context, cl auth.Claims, in BankEntryInput) (string, error) {
	d, err := in.normalize()
	if err != nil {
		return "", err
	}
	memo := in.Memo
	if memo == "" {
		memo = "Pengeluaran kas/bank"
	}
	var cur, rate string
	var idr, foreign Money
	return s.bankJournal(ctx, cl, "payment", d, memo, in.Amount, func(ctx context.Context, tx pgx.Tx) ([]Line, error) {
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return nil, err
		}
		if err := counterAccountOK(ctx, tx, in.AccountID); err != nil {
			return nil, err
		}
		if cur, rate, idr, foreign, err = bankFX(ctx, tx, cl, in.CashAccountID, in.Date, in.Currency, in.FXRate, in.Amount, in.AmountForeign); err != nil {
			return nil, err
		}
		return []Line{{AccountID: in.AccountID, Debit: idr}, {AccountID: in.CashAccountID, Credit: idr}}, nil
	}, func(ctx context.Context, tx pgx.Tx, jid uuid.UUID) error {
		return logBankFX(ctx, tx, cl, jid, in.CashAccountID, d, cur, rate, "payment", foreign)
	})
}

func (s *Service) Transfer(ctx context.Context, cl auth.Claims, in TransferInput) (string, error) {
	d, err := in.normalize()
	if err != nil {
		return "", err
	}
	memo := in.Memo
	if memo == "" {
		memo = "Transfer antar kas/bank"
	}
	var cur, rate string
	var idr, foreign Money
	return s.bankJournal(ctx, cl, "transfer", d, memo, in.Amount, func(ctx context.Context, tx pgx.Tx) ([]Line, error) {
		if err := cashAccountOK(ctx, tx, in.ToAccountID); err != nil {
			return nil, err
		}
		if err := cashAccountOK(ctx, tx, in.FromAccountID); err != nil {
			return nil, err
		}
		toCur, err := accountCurrency(ctx, tx, in.ToAccountID)
		if err != nil {
			return nil, err
		}
		fromCur, err := accountCurrency(ctx, tx, in.FromAccountID)
		if err != nil {
			return nil, err
		}
		if toCur != fromCur {
			return nil, ErrFXCurrencyMismatch
		}
		if cur, rate, idr, foreign, err = bankFX(ctx, tx, cl, in.FromAccountID, in.Date, in.Currency, in.FXRate, in.Amount, in.AmountForeign); err != nil {
			return nil, err
		}
		return []Line{{AccountID: in.ToAccountID, Debit: idr}, {AccountID: in.FromAccountID, Credit: idr}}, nil
	}, func(ctx context.Context, tx pgx.Tx, jid uuid.UUID) error {
		if err := logBankFX(ctx, tx, cl, jid, in.FromAccountID, d, cur, rate, "transfer_out", foreign); err != nil {
			return err
		}
		return logBankFX(ctx, tx, cl, jid, in.ToAccountID, d, cur, rate, "transfer_in", foreign)
	})
}
