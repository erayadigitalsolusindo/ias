package ledger

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
	siakmail "siak/internal/mail"
)

type Service struct {
	co           *company.Service
	mail         siakmail.Sender
	refreshRates func(context.Context)
}

// WithMail memasang pengirim email (opsional; tanpa ini pengiriman faktur ditolak).
func (s *Service) WithMail(m siakmail.Sender) *Service { s.mail = m; return s }

// WithRates memasang penyegar kurs provider (opsional; tanpa ini kurs terbaru = isi tabel kurs).
func (s *Service) WithRates(refresh func(context.Context)) *Service {
	s.refreshRates = refresh
	return s
}

func New(co *company.Service) *Service { return &Service{co: co} }

type Account struct {
	ID            uuid.UUID  `json:"id"`
	Code          string     `json:"code"`
	Name          string     `json:"name"`
	Class         string     `json:"class"`
	ParentID      *uuid.UUID `json:"parent_id"`
	IsGroup       bool       `json:"is_group"`
	IsCashBank    bool       `json:"is_cash_bank"`
	Currency      string     `json:"currency"` // IDR atau kode valas untuk akun kas/bank
	Active        bool       `json:"active"`
	NormalBalance string     `json:"normal_balance"`
	InUse         bool       `json:"in_use"` // punya baris jurnal
	PlSection     *string    `json:"pl_section"`
	IsContra      bool       `json:"is_contra"`
	MustHave      bool       `json:"must_have"`
	Locked        bool       `json:"locked"`
	Subledger     string     `json:"subledger"`
	DeprMethod    *string    `json:"depr_method"`
	Noncurrent    bool       `json:"noncurrent"`
}

type AccountInput struct {
	Code       string     `json:"code"`
	Name       string     `json:"name"`
	Class      string     `json:"class"`
	ParentID   *uuid.UUID `json:"parent_id"`
	IsGroup    bool       `json:"is_group"`
	IsCashBank bool       `json:"is_cash_bank"`
	Currency   string     `json:"currency"` // kosong = IDR; hanya berarti untuk akun kas/bank
	Active     *bool      `json:"active"`
	PlSection  string     `json:"pl_section"` // kosong: ikut induk, lalu default revenue/opex
	IsContra   bool       `json:"is_contra"`
	Subledger  string     `json:"subledger"`   // none|contact|item|fixed_asset|bank|prepaid; kosong = none
	DeprMethod string     `json:"depr_method"` // hanya untuk fixed_asset
	Noncurrent *bool      `json:"noncurrent"`  // aset tidak lancar / kewajiban jangka panjang; kosong saat mengubah = tetap
	sysKey     string
}

func (in *AccountInput) normalize() error {
	in.Code, in.Name = strings.TrimSpace(in.Code), strings.TrimSpace(in.Name)
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.Currency == "" {
		in.Currency = "IDR"
	}
	if in.Code == "" || len(in.Code) > 20 || in.Name == "" || len(in.Name) > 150 || in.IsGroup && in.IsCashBank ||
		len(in.Currency) != 3 || (in.Currency != "IDR" && !in.IsCashBank) {
		return ErrInvalid
	}
	return nil
}

// termOK: penanda jangka panjang hanya untuk aset dan kewajiban.
func (in *AccountInput) termOK(class string) bool {
	return in.Noncurrent == nil || !*in.Noncurrent || class == "asset" || class == "liability"
}

// enableCurrencyTx memastikan kode mata uang ada dan aktif untuk perusahaan (dipanggil dari COA).
func enableCurrencyTx(ctx context.Context, tx pgx.Tx, company uuid.UUID, code string) error {
	if code == "IDR" {
		return nil
	}
	_, err := tx.Exec(ctx, `INSERT INTO currencies (company_id, code, name, symbol, decimals, active)
		VALUES ($1,$2,$2,'',2,true)
		ON CONFLICT (company_id, code) DO UPDATE SET active=true`, company, code)
	return err
}

func (s *Service) Accounts(ctx context.Context, cl auth.Claims) (out []Account, err error) {
	err = s.co.Do(ctx, cl, "coa", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT a.id, a.code, a.name, a.class, a.parent_id, a.is_group, a.is_cash_bank, a.currency, a.active,
			EXISTS (SELECT 1 FROM journal_lines l WHERE l.account_id = a.id), a.pl_section, a.is_contra, a.must_have, a.locked, a.subledger, a.depr_method, a.noncurrent FROM gl_accounts a ORDER BY a.code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (a Account, err error) {
			err = r.Scan(&a.ID, &a.Code, &a.Name, &a.Class, &a.ParentID, &a.IsGroup, &a.IsCashBank, &a.Currency, &a.Active, &a.InUse,
				&a.PlSection, &a.IsContra, &a.MustHave, &a.Locked, &a.Subledger, &a.DeprMethod, &a.Noncurrent)
			a.NormalBalance = NormalBalance(a.Class, a.IsContra)
			return
		})
		return err
	})
	if out == nil {
		out = []Account{}
	}
	return
}

// checkParent: the parent must be a group of the same class, and not the account itself or one of its descendants.
// Returns the parent's laba-rugi section ("" when none).
func checkParent(ctx context.Context, tx pgx.Tx, self uuid.UUID, parent *uuid.UUID, class string) (string, error) {
	if parent == nil {
		return "", nil
	}
	var pClass string
	var pSection *string
	var pGroup bool
	if err := tx.QueryRow(ctx, `SELECT class, is_group, pl_section FROM gl_accounts WHERE id = $1`, *parent).Scan(&pClass, &pGroup, &pSection); err != nil {
		return "", ErrInvalid
	}
	if !pGroup || pClass != class {
		return "", ErrInvalid
	}
	var cyc bool
	err := tx.QueryRow(ctx, `WITH RECURSIVE d AS (SELECT id FROM gl_accounts WHERE id = $1 UNION SELECT a.id FROM gl_accounts a JOIN d ON a.parent_id = d.id)
		SELECT EXISTS (SELECT 1 FROM d WHERE id = $2)`, self, *parent).Scan(&cyc)
	if err != nil {
		return "", err
	}
	if cyc {
		return "", ErrInvalid
	}
	if pSection == nil {
		return "", nil
	}
	return *pSection, nil
}

func markCOA(ctx context.Context, tx pgx.Tx, company uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE company_onboarding SET done_at = now() WHERE company_id = $1 AND step = 'coa' AND done_at IS NULL`, company)
	return err
}

// createAccountTx applies the same rules as a manual account entry (validation, parent check,
// onboarding step, activity log). Imports reuse it so they never bypass the rules.
func createAccountTx(ctx context.Context, tx pgx.Tx, cl auth.Claims, id uuid.UUID, in AccountInput) error {
	if err := in.normalize(); err != nil || !validClass(in.Class) || in.IsCashBank && in.Class != "asset" || !in.termOK(in.Class) {
		return ErrInvalid
	}
	pSection, err := checkParent(ctx, tx, id, in.ParentID, in.Class)
	if err != nil {
		return err
	}
	if in.PlSection == "" {
		in.PlSection = pSection
	}
	pl, ok := PLSection(in.Class, in.PlSection)
	if in.Subledger == "" {
		in.Subledger = "none"
	}
	if !ok || !checkSubledger(in.Class, in.Subledger, in.DeprMethod, in.IsGroup, in.IsCashBank) {
		return ErrInvalid
	}
	if err := enableCurrencyTx(ctx, tx, cl.Company, in.Currency); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO gl_accounts (id, company_id, code, name, class, parent_id, is_group, is_cash_bank, currency, pl_section, is_contra, sys_key, subledger, depr_method, noncurrent)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,NULLIF($10,''),$11,NULLIF($12,''),$13,NULLIF($14,''),COALESCE($15,false))`,
		id, cl.Company, in.Code, in.Name, in.Class, in.ParentID, in.IsGroup, in.IsCashBank, in.Currency, pl, in.IsContra, in.sysKey, in.Subledger, in.DeprMethod, in.Noncurrent); err != nil {
		return err
	}
	if err := markCOA(ctx, tx, cl.Company); err != nil {
		return err
	}
	return activity.Log(ctx, tx, cl.Company, cl.Account, "account.create", "account", in.Code, map[string]any{"id": id, "name": in.Name})
}

func (s *Service) CreateAccount(ctx context.Context, cl auth.Claims, in AccountInput) (id uuid.UUID, err error) {
	if err = in.normalize(); err != nil || !validClass(in.Class) || in.IsCashBank && in.Class != "asset" {
		return uuid.Nil, ErrInvalid
	}
	id = uuid.New()
	err = s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		return createAccountTx(ctx, tx, cl, id, in)
	})
	return
}

// UpdateAccount edits an account. Class never changes; code and group-ness are locked once journals use the account.
func (s *Service) UpdateAccount(ctx context.Context, cl auth.Claims, id uuid.UUID, in AccountInput) error {
	if err := in.normalize(); err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "coa", "edit", func(tx pgx.Tx) error {
		var code, class, currency string
		var wasGroup, wasCash, inUse, hasKids, mustHave, locked bool
		err := tx.QueryRow(ctx, `SELECT code, class, is_group, is_cash_bank, currency, must_have, locked, EXISTS (SELECT 1 FROM journal_lines WHERE account_id = $1),
			EXISTS (SELECT 1 FROM gl_accounts WHERE parent_id = $1) FROM gl_accounts WHERE id = $1 FOR UPDATE`, id).Scan(&code, &class, &wasGroup, &wasCash, &currency, &mustHave, &locked, &inUse, &hasKids)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if !in.termOK(class) {
			return ErrInvalid
		}
		if in.IsCashBank && class != "asset" || inUse && (in.Code != code || in.IsGroup || in.Currency != currency) || hasKids && !in.IsGroup {
			return ErrAccountInUse
		}
		// Terkunci (warisan COA grup): tak boleh diubah sama sekali. Must-have: nama boleh, tapi tetap aktif dan strukturnya tetap.
		if locked || mustHave && (in.Code != code || in.IsGroup != wasGroup || in.IsCashBank != wasCash || in.Active != nil && !*in.Active) {
			return ErrAccountLocked
		}
		if err := enableCurrencyTx(ctx, tx, cl.Company, in.Currency); err != nil {
			return err
		}
		if _, err := checkParent(ctx, tx, id, in.ParentID, class); err != nil {
			return err
		}
		active := true
		if in.Active != nil {
			active = *in.Active
		}
		if _, err := tx.Exec(ctx, `UPDATE gl_accounts SET code=$2, name=$3, parent_id=$4, is_group=$5, is_cash_bank=$6, active=$7, currency=$8, noncurrent=COALESCE($9, noncurrent) WHERE id=$1`,
			id, in.Code, in.Name, in.ParentID, in.IsGroup, in.IsCashBank, active, in.Currency, in.Noncurrent); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "account.update", "account", in.Code, map[string]any{"id": id, "active": active})
	})
}

// DeleteAccount: forbidden when the account has children or journal lines (deactivate instead).
func (s *Service) DeleteAccount(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "coa", "delete", func(tx pgx.Tx) error {
		var code string
		var busy, protected bool
		err := tx.QueryRow(ctx, `SELECT code, EXISTS (SELECT 1 FROM journal_lines WHERE account_id = $1) OR EXISTS (SELECT 1 FROM gl_accounts WHERE parent_id = $1),
			must_have OR locked FROM gl_accounts WHERE id = $1 FOR UPDATE`, id).Scan(&code, &busy, &protected)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if busy {
			return ErrAccountInUse
		}
		if protected {
			return ErrAccountLocked
		}
		if _, err := tx.Exec(ctx, `DELETE FROM gl_accounts WHERE id = $1`, id); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "account.delete", "account", code, map[string]any{"id": id})
	})
}

// ApplyTemplate fills an empty COA from a built-in template ("jasa" | "dagang").
func (s *Service) ApplyTemplate(ctx context.Context, cl auth.Claims, key string) error {
	tpl, ok := templates[key]
	if !ok {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "coa", "create", func(tx pgx.Tx) error {
		locked, err := emptyCOA(ctx, tx, cl.Company)
		if err != nil {
			return err
		}
		ids, pls := map[string]uuid.UUID{}, map[string]string{}
		for _, a := range tpl { // induk selalu mendahului anak di templat
			id := uuid.New()
			ids[a.Code] = id
			var parent *uuid.UUID
			if a.Parent != "" {
				p := ids[a.Parent]
				parent = &p
				if a.PL == "" {
					a.PL = pls[a.Parent]
				}
			}
			pl, _ := PLSection(a.Class, a.PL)
			pls[a.Code] = pl
			if _, err := tx.Exec(ctx, `INSERT INTO gl_accounts (id, company_id, code, name, class, parent_id, is_group, is_cash_bank,
				pl_section, is_contra, must_have, sys_key, subledger, depr_method, locked)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,NULLIF($9,''),$10,$11,NULLIF($12,''),COALESCE(NULLIF($13,''),'none'),NULLIF($14,''),$15)`,
				id, cl.Company, a.Code, a.Name, a.Class, parent, a.Group, a.CashBank, pl, a.Contra, a.MustHave, a.SysKey, a.Subledger, a.Depr, locked); err != nil {
				return err
			}
		}
		if err := markCOA(ctx, tx, cl.Company); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "coa.template", "coa", key, map[string]any{"accounts": len(tpl)})
	})
}
