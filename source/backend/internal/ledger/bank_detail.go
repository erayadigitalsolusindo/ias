package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// StatementFormat: pemetaan kolom laporan mutasi bank (CSV) yang disimpan per rekening, dipakai impor mutasi.
type StatementFormat struct {
	Delimiter  string `json:"delimiter"`   // "," ";" "tab"
	HeaderRows int    `json:"header_rows"` // baris yang dilewati
	DateFormat string `json:"date_format"` // iso (2026-01-31) | dmy (31/01/2026) | mdy (01/31/2026)
	DateCol    int    `json:"date_col"`    // indeks kolom dimulai 0
	DescCol    int    `json:"desc_col"`
	DebitCol   *int   `json:"debit_col"`  // pasangan debit+kredit, atau AmountCol bertanda
	CreditCol  *int   `json:"credit_col"` // (positif = uang masuk)
	AmountCol  *int   `json:"amount_col"`
	BalanceCol *int   `json:"balance_col"`
}

func (f StatementFormat) valid() bool {
	col := func(p *int) bool { return p == nil || *p >= 0 && *p <= 50 }
	split := f.DebitCol != nil && f.CreditCol != nil
	single := f.AmountCol != nil
	return slices.Contains([]string{",", ";", "tab"}, f.Delimiter) && slices.Contains([]string{"iso", "dmy", "mdy"}, f.DateFormat) &&
		f.HeaderRows >= 0 && f.HeaderRows <= 20 && f.DateCol >= 0 && f.DateCol <= 50 && f.DescCol >= 0 && f.DescCol <= 50 &&
		col(f.DebitCol) && col(f.CreditCol) && col(f.AmountCol) && col(f.BalanceCol) &&
		split != single && (f.DebitCol == nil) == (f.CreditCol == nil)
}

type BankAccount struct {
	AccountID       uuid.UUID        `json:"account_id"`
	Code            string           `json:"code"`
	Name            string           `json:"name"`
	BankName        string           `json:"bank_name"`
	AccountNumber   string           `json:"account_number"`
	AccountName     string           `json:"account_name"`
	StatementFormat *StatementFormat `json:"statement_format"`
	Opening         Money            `json:"opening"` // saldo awal dari jurnal pembuka (draf/posted), 0 bila belum ada
}

type BankDetailInput struct {
	BankName        string           `json:"bank_name"`
	AccountNumber   string           `json:"account_number"`
	AccountName     string           `json:"account_name"`
	StatementFormat *StatementFormat `json:"statement_format"`
}

type OpeningCashInput struct {
	Date   string `json:"date"` // bulan pertama tahun buku
	Amount Money  `json:"amount"`
}

func (s *Service) BankAccounts(ctx context.Context, cl auth.Claims) (out []BankAccount, err error) {
	err = s.co.Do(ctx, cl, "banking", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, COALESCE(b.bank_name,''), COALESCE(b.account_number,''), COALESCE(b.account_name,''), b.statement_format,
			COALESCE((SELECT (sum(l.debit - l.credit)*100)::bigint FROM journal_lines l JOIN journals j ON j.id = l.journal_id
				WHERE j.kind = 'opening' AND l.account_id = a.id), 0)
			FROM gl_accounts a LEFT JOIN bank_accounts b ON b.account_id = a.id
			WHERE a.is_cash_bank AND a.active ORDER BY a.code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (x BankAccount, err error) {
			var raw []byte
			if err = r.Scan(&x.AccountID, &x.Code, &x.Name, &x.BankName, &x.AccountNumber, &x.AccountName, &raw, &x.Opening); err != nil {
				return
			}
			if raw != nil {
				x.StatementFormat = &StatementFormat{}
				err = json.Unmarshal(raw, x.StatementFormat)
			}
			return
		})
		return err
	})
	if out == nil {
		out = []BankAccount{}
	}
	return
}

func cashBankAccount(ctx context.Context, tx pgx.Tx, id uuid.UUID) (code string, err error) {
	err = tx.QueryRow(ctx, `SELECT code FROM gl_accounts WHERE id = $1 AND is_cash_bank AND active`, id).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrAccountInvalid
	}
	return
}

func (s *Service) SaveBankDetail(ctx context.Context, cl auth.Claims, id uuid.UUID, in BankDetailInput) error {
	in.BankName, in.AccountNumber, in.AccountName = strings.TrimSpace(in.BankName), strings.TrimSpace(in.AccountNumber), strings.TrimSpace(in.AccountName)
	if len(in.BankName) > 100 || len(in.AccountNumber) > 40 || len(in.AccountName) > 150 || in.StatementFormat != nil && !in.StatementFormat.valid() {
		return ErrInvalid
	}
	var raw []byte
	if in.StatementFormat != nil {
		raw, _ = json.Marshal(in.StatementFormat)
	}
	return s.co.Do(ctx, cl, "banking", "create", func(tx pgx.Tx) error {
		code, err := cashBankAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO bank_accounts (company_id, account_id, bank_name, account_number, account_name, statement_format) VALUES ($1,$2,$3,$4,$5,$6)
			ON CONFLICT (account_id) DO UPDATE SET bank_name=EXCLUDED.bank_name, account_number=EXCLUDED.account_number, account_name=EXCLUDED.account_name, statement_format=EXCLUDED.statement_format`,
			cl.Company, id, in.BankName, in.AccountNumber, in.AccountName, raw); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "bank.detail", "account", code, map[string]any{"id": id, "bank": in.BankName})
	})
}

// SetOpeningCash mengisi saldo awal satu akun kas/bank ke jurnal pembuka draf tahun buku (membuatnya bila belum ada),
// tanpa mengganggu baris akun lain. Lawan (modal) dilengkapi di halaman Saldo awal; jurnal baru bisa diposting bila berimbang.
func (s *Service) SetOpeningCash(ctx context.Context, cl auth.Claims, id uuid.UUID, in OpeningCashInput) error {
	d, err := parseDate(in.Date)
	if err != nil || in.Amount < 0 || in.Amount > Money(maxMoney) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		if _, err := cashBankAccount(ctx, tx, id); err != nil {
			return err
		}
		var year int
		if err := tx.QueryRow(ctx, `SELECT fiscal_year FROM accounting_periods WHERE $1::date BETWEEN start_date AND end_date`, d).Scan(&year); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNoPeriod
			}
			return err
		}
		memo, lines := "Saldo awal", []Line{}
		var jid uuid.UUID
		switch err := tx.QueryRow(ctx, `SELECT id, memo FROM journals WHERE kind='opening' AND fiscal_year=$1`, year).Scan(&jid, &memo); {
		case err == nil:
			rows, err := tx.Query(ctx, `SELECT account_id, (debit*100)::bigint, (credit*100)::bigint, memo, cost_center_id FROM journal_lines WHERE journal_id=$1 AND account_id <> $2 ORDER BY line_no`, jid, id)
			if err != nil {
				return err
			}
			if lines, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (l Line, err error) {
				err = r.Scan(&l.AccountID, &l.Debit, &l.Credit, &l.Memo, &l.CostCenterID)
				return
			}); err != nil {
				return err
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		if in.Amount > 0 {
			lines = append(lines, Line{AccountID: id, Debit: in.Amount})
		}
		_, err := saveOpeningTx(ctx, tx, cl, JournalInput{Date: in.Date, Memo: memo, Lines: lines})
		return err
	})
}
