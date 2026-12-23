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

// Ekuitas & pemegang saham (W10): master pemegang saham, setoran modal, prive, dividen, pinjaman pemilik.
// Setiap transaksi = satu jurnal posted (aturan posting yang sama) + satu baris sub-ledger `equity_entries`.

var ErrEquityAccount = errors.New("EQUITY_ACCOUNT_INVALID") // kode akun bawaan ada tetapi kelasnya salah

type Shareholder struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Shares int64     `json:"shares"`
	Active bool      `json:"active"`
}

type ShareholderInput struct {
	Name   string `json:"name"`
	Shares int64  `json:"shares"`
	Active *bool  `json:"active"`
}

func (in *ShareholderInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 150 || in.Shares < 0 || in.Shares > 1e12 {
		return ErrInvalid
	}
	return nil
}

func (s *Service) Shareholders(ctx context.Context, cl auth.Claims) (out []Shareholder, err error) {
	err = s.co.Do(ctx, cl, "journal", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, shares, active FROM shareholders ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Shareholder])
		return err
	})
	if out == nil {
		out = []Shareholder{}
	}
	return
}

func (s *Service) CreateShareholder(ctx context.Context, cl auth.Claims, in ShareholderInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil {
		return
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "settings", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO shareholders (id, company_id, name, shares) VALUES ($1,$2,$3,$4)`, id, cl.Company, in.Name, in.Shares); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "shareholder.create", "shareholder", id.String(), map[string]any{"name": in.Name})
	})
	return
}

func (s *Service) UpdateShareholder(ctx context.Context, cl auth.Claims, id uuid.UUID, in ShareholderInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	active := in.Active == nil || *in.Active
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE shareholders SET name=$2, shares=$3, active=$4 WHERE id=$1`, id, in.Name, in.Shares, active)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "shareholder.update", "shareholder", id.String(), map[string]any{"name": in.Name})
	})
}

type EquityEntryInput struct {
	Kind          string    `json:"kind"` // capital | draw | dividend | loan_in | loan_repay
	ShareholderID uuid.UUID `json:"shareholder_id"`
	Date          string    `json:"date"`
	Amount        Money     `json:"amount"`
	CashAccountID uuid.UUID `json:"cash_account_id"`
	Memo          string    `json:"memo"`
}

// equityAccts: akun lawan tiap jenis dan sisi akun ekuitas/kewajiban (true = debit). Kas/bank di sisi sebaliknya.
var equityAccts = map[string]struct {
	Acct  sysAcct
	Debit bool
	Memo  string
}{
	"capital":    {sysAccts["capital"], false, "Setoran modal"},
	"draw":       {sysAccts["draw"], true, "Prive pemilik"},
	"dividend":   {sysAccts["dividend"], true, "Dividen"},
	"loan_in":    {sysAccts["owner_loan"], false, "Pinjaman dari pemilik"},
	"loan_repay": {sysAccts["owner_loan"], true, "Pelunasan pinjaman pemilik"},
}

// sysAcct: akun yang dibuat/dicari sistem lewat sys_key (bukan nomor), supaya renomor COA tidak merusak logika.
type sysAcct struct {
	Key, Code, Name, Class, PL, Parent string
	Contra                             bool
}

var sysAccts = map[string]sysAcct{
	"capital":        {"capital", "3101", "Modal Disetor", "equity", "", "3000", false},
	"draw":           {"draw", "3102", "Prive", "equity", "", "3000", true},
	"dividend":       {"dividend", "3105", "Dividen", "equity", "", "3000", true},
	"owner_loan":     {"owner_loan", "2303", "Utang kepada Pemilik", "liability", "", "2300", false},
	"financing_loan": {"financing_loan", "2304", "Utang Pembiayaan", "liability", "", "2300", false},
	"bank_interest":  {"bank_interest", "5301", "Beban Bunga & Administrasi Bank", "expense", "other_expense", "5300", false},
}

// ensureAccount returns the account carrying a.Key (or, for COAs made before sys_key, the account with a.Code),
// creating it (under parent, if present) when missing.
func ensureAccount(ctx context.Context, tx pgx.Tx, cl auth.Claims, a sysAcct) (uuid.UUID, error) {
	var id uuid.UUID
	var cls string
	var active, group bool
	switch err := tx.QueryRow(ctx, `SELECT id, class, active, is_group FROM gl_accounts WHERE sys_key = $1 OR (sys_key IS NULL AND code = $2)
		ORDER BY sys_key IS NULL LIMIT 1`, a.Key, a.Code).Scan(&id, &cls, &active, &group); {
	case err == nil:
		if cls != a.Class || !active || group {
			return uuid.Nil, ErrEquityAccount
		}
		return id, nil
	case !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, err
	}
	var parent *uuid.UUID
	var pid uuid.UUID
	var pgroup bool
	var pclass string
	if err := tx.QueryRow(ctx, `SELECT id, is_group, class FROM gl_accounts WHERE code = $1`, a.Parent).Scan(&pid, &pgroup, &pclass); err == nil && pgroup && pclass == a.Class {
		parent = &pid
	}
	id = uuid.New()
	return id, createAccountTx(ctx, tx, cl, id, AccountInput{Code: a.Code, Name: a.Name, Class: a.Class, ParentID: parent, PlSection: a.PL, IsContra: a.Contra, sysKey: a.Key})
}

func (s *Service) EquityEntry(ctx context.Context, cl auth.Claims, in EquityEntryInput) (number string, err error) {
	spec, ok := equityAccts[in.Kind]
	d, derr := parseDate(in.Date)
	in.Memo = strings.TrimSpace(in.Memo)
	if !ok || derr != nil || len(in.Memo) > 500 || d.Year() < 2000 || d.Year() > 2100 ||
		in.Amount <= 0 || in.Amount > Money(maxMoney) || in.ShareholderID == uuid.Nil || in.CashAccountID == uuid.Nil {
		return "", ErrInvalid
	}
	memo := in.Memo
	if memo == "" {
		memo = spec.Memo
	}
	err = s.co.Do(ctx, cl, "journal", "create", func(tx pgx.Tx) error {
		var active bool
		if err := tx.QueryRow(ctx, `SELECT active FROM shareholders WHERE id = $1`, in.ShareholderID).Scan(&active); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound // FK melewati RLS: periksa lewat RLS dulu
			}
			return err
		}
		if !active {
			return ErrInvalid
		}
		if err := cashAccountOK(ctx, tx, in.CashAccountID); err != nil {
			return err
		}
		eq, err := ensureAccount(ctx, tx, cl, spec.Acct)
		if err != nil {
			return err
		}
		lines := []Line{{AccountID: eq, Credit: in.Amount}, {AccountID: in.CashAccountID, Debit: in.Amount}}
		if spec.Debit {
			lines = []Line{{AccountID: eq, Debit: in.Amount}, {AccountID: in.CashAccountID, Credit: in.Amount}}
		}
		jid := uuid.New()
		if _, err = tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by) VALUES ($1,$2,$3,$4,$5)`, jid, cl.Company, d, memo, cl.Account); err != nil {
			return err
		}
		if err = saveLines(ctx, tx, cl.Company, jid, lines); err != nil {
			return err
		}
		if number, err = postDraft(ctx, tx, cl, jid); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO equity_entries (company_id, shareholder_id, kind, entry_date, amount, journal_id) VALUES ($1,$2,$3,$4,$5::numeric,$6)`,
			cl.Company, in.ShareholderID, in.Kind, d, in.Amount.String(), jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "equity."+in.Kind, "journal", number, map[string]any{"id": jid, "kind": in.Kind, "amount": in.Amount.String(), "shareholder": in.ShareholderID})
	})
	return
}

// EquityRow = posisi satu pemegang saham. Entri yang jurnalnya sudah dibalik tidak dihitung.
type EquityRow struct {
	ShareholderID uuid.UUID `json:"shareholder_id"`
	Name          string    `json:"name"`
	Shares        int64     `json:"shares"`
	PaidIn        Money     `json:"paid_in"`    // modal disetor
	Draws         Money     `json:"draws"`      // prive
	Dividends     Money     `json:"dividends"`  // dividen
	OwnerLoan     Money     `json:"owner_loan"` // hutang kepada pemilik (masuk - lunas)
}

type EquityLedger struct {
	AsOf string      `json:"as_of"`
	Rows []EquityRow `json:"rows"`
}

func (s *Service) EquityLedger(ctx context.Context, cl auth.Claims, asOf string) (out EquityLedger, err error) {
	var d time.Time
	if asOf == "" {
		d = time.Now()
		asOf = d.Format("2006-01-02")
	} else if d, err = parseDate(asOf); err != nil || d.Year() < 2000 || d.Year() > 2100 {
		return out, ErrInvalid
	}
	out.AsOf = asOf
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT h.id, h.name, h.shares,
			COALESCE(SUM(CASE WHEN e.kind = 'capital'    THEN (e.amount*100)::bigint END), 0)::bigint,
			COALESCE(SUM(CASE WHEN e.kind = 'draw'       THEN (e.amount*100)::bigint END), 0)::bigint,
			COALESCE(SUM(CASE WHEN e.kind = 'dividend'   THEN (e.amount*100)::bigint END), 0)::bigint,
			COALESCE(SUM(CASE WHEN e.kind = 'loan_in'    THEN (e.amount*100)::bigint
			                  WHEN e.kind = 'loan_repay' THEN -(e.amount*100)::bigint END), 0)::bigint
			FROM shareholders h
			LEFT JOIN equity_entries e ON e.shareholder_id = h.id AND e.entry_date <= $1
				AND NOT EXISTS (SELECT 1 FROM journals r WHERE r.reverses_id = e.journal_id)
			GROUP BY h.id ORDER BY h.name`, d)
		if err != nil {
			return err
		}
		out.Rows, err = pgx.CollectRows(rows, pgx.RowToStructByPos[EquityRow])
		return err
	})
	if out.Rows == nil {
		out.Rows = []EquityRow{}
	}
	return
}

// DeleteShareholder hanya untuk pemegang saham tanpa transaksi (FK equity_entries); selain itu nonaktifkan.
func (s *Service) DeleteShareholder(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.remove(ctx, cl, id, "settings", "shareholder", `DELETE FROM shareholders WHERE id=$1`)
}
