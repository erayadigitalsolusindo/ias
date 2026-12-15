package ledger

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W34: aset tetap — daftar, penyusutan komersial bulanan, perolehan dari tagihan pembelian, pelepasan.
// Semua jurnal dibuat sebagai DRAF (posting manual lewat menu Jurnal). Penyusutan fiskal bukan bagian W34.
//
// Aturan penyusutan (sen, bilangan bulat):
//   - bulan pertama = bulan in_service_on, dihitung penuh; bulan pelepasan tidak disusutkan;
//   - garis lurus: (biaya − sisa)/umur, sisa pembulatan masuk bulan terakhir;
//   - saldo menurun: nilai buku awal × tarif/12, tidak pernah di bawah nilai sisa, bulan terakhir menghabiskan sisa.

type AssetSettings struct {
	Asset    *uuid.UUID `json:"asset_account_id"`
	Accum    *uuid.UUID `json:"accum_account_id"`
	Expense  *uuid.UUID `json:"depr_expense_account_id"`
	GainLoss *uuid.UUID `json:"gain_loss_account_id"`
}

type AssetInput struct {
	Name        string `json:"name"`
	Category    string `json:"category"`
	Memo        string `json:"memo"`
	AcquiredOn  string `json:"acquired_on"`
	InServiceOn string `json:"in_service_on"` // kosong = tanggal perolehan
	Cost        Money  `json:"cost"`
	Salvage     Money  `json:"salvage"`
	LifeMonths  int    `json:"life_months"`
	Method      string `json:"method"`
	RateBP      int    `json:"rate_bp"` // saldo menurun: tarif tahunan, 2500 = 25%
}

type Asset struct {
	ID               uuid.UUID  `json:"id"`
	Number           string     `json:"number"`
	Name             string     `json:"name"`
	Category         string     `json:"category"`
	Memo             string     `json:"memo"`
	AcquiredOn       string     `json:"acquired_on"`
	InServiceOn      string     `json:"in_service_on"`
	Cost             Money      `json:"cost"`
	Salvage          Money      `json:"salvage"`
	LifeMonths       int        `json:"life_months"`
	Method           string     `json:"method"`
	RateBP           int        `json:"rate_bp"`
	BillID           *uuid.UUID `json:"bill_id"`
	BillNumber       *string    `json:"bill_number"`
	AcqJournalID     *uuid.UUID `json:"acq_journal_id"`
	Status           string     `json:"status"`
	DisposedOn       *string    `json:"disposed_on"`
	DisposalProceeds *Money     `json:"disposal_proceeds"`
	DisposalNumber   *string    `json:"disposal_number"`
	DisposalJournal  *uuid.UUID `json:"disposal_journal_id"`
	Accum            Money      `json:"accum"`
	Book             Money      `json:"book"`
	DeprMonths       int        `json:"depr_months"`
	FiscalGroup      string     `json:"fiscal_group"`
	FiscalMethod     string     `json:"fiscal_method"`
}

type AssetRegister struct {
	AsOf       string  `json:"as_of"`
	Assets     []Asset `json:"assets"`
	TotalCost  Money   `json:"total_cost"`
	TotalAccum Money   `json:"total_accum"`
	TotalBook  Money   `json:"total_book"`
}

type AssetScheduleRow struct {
	AssetID    uuid.UUID `json:"asset_id"`
	Number     string    `json:"number"`
	Name       string    `json:"name"`
	Period     string    `json:"period"`
	Amount     Money     `json:"amount"`
	AccumAfter Money     `json:"accum_after"`
	BookAfter  Money     `json:"book_after"`
	Posted     bool      `json:"posted"` // sudah ada barisnya di run penyusutan
}

type DeprRun struct {
	Period        string     `json:"period"`
	Total         Money      `json:"total"`
	Assets        int        `json:"assets"`
	JournalID     *uuid.UUID `json:"journal_id"`
	JournalStatus *string    `json:"journal_status"`
}

type AssetBillCap struct {
	BillID        uuid.UUID `json:"bill_id"`
	Number        string    `json:"number"`
	DocDate       string    `json:"doc_date"`
	Capitalizable Money     `json:"capitalizable"` // sisa nilai beban tagihan yang belum dijadikan aset
}

type DisposeInput struct {
	Date      string     `json:"date"`
	Proceeds  Money      `json:"proceeds"`
	AccountID *uuid.UUID `json:"account_id"` // akun penerimaan hasil jual (wajib bila hasil > 0)
}

// ---- hitungan murni ----

func monthIdx(t time.Time) int { return t.Year()*12 + int(t.Month()) - 1 }

func idxPeriod(i int) string { return fmt.Sprintf("%04d-%02d", i/12, i%12+1) }

func periodIdx(p string) (int, error) {
	d, err := time.Parse("2006-01", p)
	if err != nil {
		return 0, ErrInvalid
	}
	return monthIdx(d), nil
}

// deprSchedule: beban penyusutan per bulan selama umur aset (indeks 0 = bulan mulai dipakai).
func deprSchedule(cost, salvage Money, life int, method string, rateBP int) []Money {
	out := make([]Money, life)
	book := cost
	for k := range out {
		var amt Money
		switch {
		case k == life-1:
			amt = book - salvage
		case method == "declining_balance":
			amt = muldiv(120000, int64(book), int64(rateBP))
		case method == "double_declining": // 200%/umur per bulan; beralih ke garis lurus saat lebih besar
			amt = muldiv(int64(life), int64(book), 2)
			if sl := (book - salvage) / Money(life-k); sl > amt {
				amt = sl
			}
		case method == "sum_of_years": // umur kelipatan 12 bulan (divalidasi); beban tahunan dibagi 12
			n := life / 12
			amt = muldiv(int64(n*(n+1)/2*12), int64(cost-salvage), int64(n-k/12))
		default:
			amt = (cost - salvage) / Money(life)
		}
		if amt > book-salvage {
			amt = book - salvage
		}
		out[k] = amt
		book -= amt
	}
	return out
}

type assetN struct {
	AssetInput
	acq, svc time.Time
}

func (in AssetInput) normalize() (assetN, error) {
	n := assetN{AssetInput: in}
	var err error
	n.Name, n.Category, n.Memo = strings.TrimSpace(in.Name), strings.TrimSpace(in.Category), strings.TrimSpace(in.Memo)
	if n.acq, err = parseDate(in.AcquiredOn); err != nil {
		return n, ErrInvalid
	}
	n.svc = n.acq
	if in.InServiceOn != "" {
		if n.svc, err = parseDate(in.InServiceOn); err != nil {
			return n, ErrInvalid
		}
	}
	switch {
	case n.Name == "" || len(n.Name) > 200 || len(n.Category) > 100 || len(n.Memo) > 500,
		n.acq.Year() < 2000 || n.acq.Year() > 2100 || n.svc.Before(n.acq) || n.svc.Year() > 2100,
		in.Cost <= 0 || in.Cost > maxMoney || in.Salvage < 0 || in.Salvage >= in.Cost,
		in.LifeMonths < 1 || in.LifeMonths > 600,
		in.Method != "straight_line" && in.Method != "declining_balance" && in.Method != "double_declining" && in.Method != "sum_of_years",
		in.Method == "sum_of_years" && in.LifeMonths%12 != 0,
		in.Method == "declining_balance" && (in.RateBP < 1 || in.RateBP > 10000):
		return n, ErrInvalid
	}
	if in.Method != "declining_balance" {
		n.RateBP = 0
	}
	return n, nil
}

// ---- setelan akun ----

func (s *Service) AssetSettings(ctx context.Context, cl auth.Claims) (out AssetSettings, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT asset_account_id, accum_account_id, depr_expense_account_id, gain_loss_account_id FROM asset_settings`).
			Scan(&out.Asset, &out.Accum, &out.Expense, &out.GainLoss)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

func (s *Service) SaveAssetSettings(ctx context.Context, cl auth.Claims, in AssetSettings) error {
	if in.Asset == nil || in.Accum == nil || in.Expense == nil || in.GainLoss == nil {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		for _, c := range []struct {
			id      *uuid.UUID
			classes []string
		}{{in.Asset, []string{"asset"}}, {in.Accum, []string{"asset"}},
			{in.Expense, []string{"expense", "cogs", "other_expense"}},
			{in.GainLoss, []string{"revenue", "other_revenue", "expense", "other_expense"}}} {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class = ANY($2))`,
				c.id, c.classes).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_settings (company_id, asset_account_id, accum_account_id, depr_expense_account_id, gain_loss_account_id)
			VALUES ($1,$2,$3,$4,$5) ON CONFLICT (company_id) DO UPDATE SET asset_account_id=$2, accum_account_id=$3, depr_expense_account_id=$4, gain_loss_account_id=$5, updated_at=now()`,
			cl.Company, in.Asset, in.Accum, in.Expense, in.GainLoss); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.settings", "asset_settings", cl.Company.String(), nil)
	})
}

func loadAssetSettings(ctx context.Context, tx pgx.Tx) (v AssetSettings, err error) {
	err = tx.QueryRow(ctx, `SELECT asset_account_id, accum_account_id, depr_expense_account_id, gain_loss_account_id FROM asset_settings`).
		Scan(&v.Asset, &v.Accum, &v.Expense, &v.GainLoss)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrAssetSettings
	}
	return v, err
}

// ---- pembantu jurnal draf ----

// assetJournalCheck: jurnal terposting tidak boleh dihapus/diganti (pola PAYROLL_JOURNAL_POSTED).
func assetJournalCheck(ctx context.Context, tx pgx.Tx, jid *uuid.UUID) error {
	if err := checkDraftJournal(ctx, tx, jid); errors.Is(err, ErrPayrollJournalPosted) {
		return ErrAssetJournalPosted
	} else {
		return err
	}
}

func assetJournalDelete(ctx context.Context, tx pgx.Tx, cl auth.Claims, jid *uuid.UUID) error {
	if err := deletePayrollJournal(ctx, tx, cl, jid); errors.Is(err, ErrPayrollJournalPosted) {
		return ErrAssetJournalPosted
	} else {
		return err
	}
}

func assertPeriodOpen(ctx context.Context, tx pgx.Tx, d time.Time) error {
	var st string
	err := tx.QueryRow(ctx, `SELECT status FROM accounting_periods WHERE start_date <= $1 AND end_date >= $1`, d).Scan(&st)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if st != "open" {
		return ErrPeriodClosed
	}
	return nil
}

// ---- daftar aset ----

const assetSelect = `SELECT a.id, a.number, a.name, a.category, a.memo, to_char(a.acquired_on,'YYYY-MM-DD'), to_char(a.in_service_on,'YYYY-MM-DD'),
	(a.cost*100)::bigint, (a.salvage*100)::bigint, a.life_months, a.method, a.rate_bp, a.bill_id,
	(SELECT b.number FROM purchase_bills b WHERE b.id=a.bill_id), a.acq_journal_id, a.status, to_char(a.disposed_on,'YYYY-MM-DD'),
	(a.disposal_proceeds*100)::bigint, a.disposal_number, a.disposal_journal_id,
	COALESCE((SELECT (d.accum_after*100)::bigint FROM asset_depreciation d WHERE d.asset_id=a.id AND d.period <= $1 ORDER BY d.period DESC LIMIT 1), 0),
	(SELECT count(*) FROM asset_depreciation d WHERE d.asset_id=a.id AND d.period <= $1),
	COALESCE(a.fiscal_group,''), COALESCE(a.fiscal_method,'')
	FROM fixed_assets a`

// loadAssets: accum dihitung sampai masa upTo (YYYY-MM). where memakai $2...
func loadAssets(ctx context.Context, tx pgx.Tx, upTo, where string, args ...any) ([]Asset, error) {
	rows, err := tx.Query(ctx, assetSelect+" "+where+" ORDER BY a.number", append([]any{upTo}, args...)...)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (a Asset, err error) {
		err = r.Scan(&a.ID, &a.Number, &a.Name, &a.Category, &a.Memo, &a.AcquiredOn, &a.InServiceOn, &a.Cost, &a.Salvage, &a.LifeMonths,
			&a.Method, &a.RateBP, &a.BillID, &a.BillNumber, &a.AcqJournalID, &a.Status, &a.DisposedOn, &a.DisposalProceeds,
			&a.DisposalNumber, &a.DisposalJournal, &a.Accum, &a.DeprMonths, &a.FiscalGroup, &a.FiscalMethod)
		a.Book = a.Cost - a.Accum
		return
	})
	if out == nil {
		out = []Asset{}
	}
	return out, err
}

func (s *Service) Assets(ctx context.Context, cl auth.Claims, status string) (out []Asset, err error) {
	if status != "" && status != "active" && status != "disposed" {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) (err error) {
		out, err = loadAssets(ctx, tx, "9999-12", `WHERE ($2 = '' OR a.status = $2)`, status)
		return
	})
	return
}

func insertAsset(ctx context.Context, tx pgx.Tx, cl auth.Claims, n assetN, billID, acqJournal *uuid.UUID) (uuid.UUID, string, error) {
	num, err := nextNumber(ctx, tx, cl.Company, "fixed_asset", n.acq.Year())
	if err != nil {
		return uuid.Nil, "", err
	}
	id := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO fixed_assets (id, company_id, number, name, category, memo, acquired_on, in_service_on, cost, salvage, life_months,
		method, rate_bp, bill_id, acq_journal_id, created_by) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9::bigint/100.0,$10::bigint/100.0,$11,$12,$13,$14,$15,$16)`,
		id, cl.Company, num, n.Name, n.Category, n.Memo, n.acq, n.svc, int64(n.Cost), int64(n.Salvage), n.LifeMonths, n.Method, n.RateBP,
		billID, acqJournal, cl.Account); err != nil {
		return uuid.Nil, "", err
	}
	return id, num, activity.Log(ctx, tx, cl.Company, cl.Account, "asset.create", "fixed_asset", id.String(), map[string]any{"number": num})
}

func (s *Service) CreateAsset(ctx context.Context, cl auth.Claims, in AssetInput) (id uuid.UUID, err error) {
	n, err := in.normalize()
	if err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) (err error) {
		id, _, err = insertAsset(ctx, tx, cl, n, nil, nil)
		return
	})
	return
}

// lockAsset mengunci baris aset; mengembalikan status, tagihan asal, biaya & tanggal perolehan, jurnal perolehan, jumlah baris penyusutan.
type lockedAsset struct {
	Status     string
	BillID     *uuid.UUID
	Cost       Money
	Acquired   time.Time
	AcqJournal *uuid.UUID
	DeprRows   int
}

func lockAsset(ctx context.Context, tx pgx.Tx, id uuid.UUID) (v lockedAsset, err error) {
	err = tx.QueryRow(ctx, `SELECT status, bill_id, (cost*100)::bigint, acquired_on, acq_journal_id,
		(SELECT count(*) FROM asset_depreciation d WHERE d.asset_id=a.id) FROM fixed_assets a WHERE id=$1 FOR UPDATE`, id).
		Scan(&v.Status, &v.BillID, &v.Cost, &v.Acquired, &v.AcqJournal, &v.DeprRows)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

// UpdateAsset: hanya aset aktif yang belum punya penyusutan. Aset dari tagihan tidak boleh ganti biaya/tanggal perolehan
// (jurnal perolehannya mengikuti biaya itu).
func (s *Service) UpdateAsset(ctx context.Context, cl auth.Claims, id uuid.UUID, in AssetInput) error {
	n, err := in.normalize()
	if err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		cur, err := lockAsset(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != "active" || cur.DeprRows > 0 || cur.BillID != nil && (cur.Cost != n.Cost || !cur.Acquired.Equal(n.acq)) {
			return ErrAssetLocked
		}
		if _, err := tx.Exec(ctx, `UPDATE fixed_assets SET name=$2, category=$3, memo=$4, acquired_on=$5, in_service_on=$6, cost=$7::bigint/100.0,
			salvage=$8::bigint/100.0, life_months=$9, method=$10, rate_bp=$11 WHERE id=$1`,
			id, n.Name, n.Category, n.Memo, n.acq, n.svc, int64(n.Cost), int64(n.Salvage), n.LifeMonths, n.Method, n.RateBP); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.update", "fixed_asset", id.String(), nil)
	})
}

func (s *Service) DeleteAsset(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		cur, err := lockAsset(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != "active" || cur.DeprRows > 0 {
			return ErrAssetLocked
		}
		if err := assetJournalCheck(ctx, tx, cur.AcqJournal); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM fixed_assets WHERE id=$1`, id); err != nil {
			return err
		}
		if err := assetJournalDelete(ctx, tx, cl, cur.AcqJournal); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.delete", "fixed_asset", id.String(), nil)
	})
}

// ---- perolehan dari tagihan pembelian (hanya membaca tagihan) ----

// billCap: nilai beban tagihan (debit akun beban bawaan pada jurnal tagihan) dikurangi yang sudah dijadikan aset.
func billCap(ctx context.Context, tx pgx.Tx, billID uuid.UUID) (c AssetBillCap, expense uuid.UUID, err error) {
	var jid uuid.UUID
	err = tx.QueryRow(ctx, `SELECT id, number, to_char(doc_date,'YYYY-MM-DD'), journal_id FROM purchase_bills WHERE id=$1 AND kind='bill'`, billID).
		Scan(&c.BillID, &c.Number, &c.DocDate, &jid)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, expense, ErrNotFound
	} else if err != nil {
		return
	}
	if err = tx.QueryRow(ctx, `SELECT expense_account_id FROM purchase_settings`).Scan(&expense); errors.Is(err, pgx.ErrNoRows) {
		return c, expense, ErrPurchaseSettings
	} else if err != nil {
		return
	}
	var debit, used Money
	if err = tx.QueryRow(ctx, `SELECT (COALESCE(sum(debit-credit),0)*100)::bigint FROM journal_lines WHERE journal_id=$1 AND account_id=$2`, jid, expense).Scan(&debit); err != nil {
		return
	}
	if err = tx.QueryRow(ctx, `SELECT (COALESCE(sum(cost),0)*100)::bigint FROM fixed_assets WHERE bill_id=$1`, billID).Scan(&used); err != nil {
		return
	}
	if c.Capitalizable = debit - used; c.Capitalizable < 0 {
		c.Capitalizable = 0
	}
	return
}

func (s *Service) AssetBillCap(ctx context.Context, cl auth.Claims, billID uuid.UUID) (out AssetBillCap, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) (err error) {
		out, _, err = billCap(ctx, tx, billID)
		return
	})
	return
}

// AssetFromBill membuat satu aset dari tagihan plus jurnal reklasifikasi draf (Dr Aset tetap, Cr Beban pembelian).
func (s *Service) AssetFromBill(ctx context.Context, cl auth.Claims, billID uuid.UUID, in AssetInput) (id uuid.UUID, err error) {
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		// Dua permintaan serentak atas tagihan yang sama tidak boleh melampaui batas kapitalisasi.
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "asset-bill:"+billID.String()); err != nil {
			return err
		}
		c, expense, err := billCap(ctx, tx, billID)
		if err != nil {
			return err
		}
		if in.AcquiredOn == "" {
			in.AcquiredOn = c.DocDate
		}
		n, err := in.normalize()
		if err != nil {
			return err
		}
		if n.Cost > c.Capitalizable {
			return ErrAssetOverCap
		}
		st, err := loadAssetSettings(ctx, tx)
		if err != nil {
			return err
		}
		if err := assertPeriodOpen(ctx, tx, n.acq); err != nil {
			return err
		}
		memo := "Kapitalisasi aset dari tagihan " + c.Number
		jid, err := payrollDraft(ctx, tx, cl, n.acq, memo, []Line{
			{AccountID: *st.Asset, Debit: n.Cost, Memo: n.Name}, {AccountID: expense, Credit: n.Cost, Memo: n.Name}})
		if err != nil {
			return err
		}
		id, _, err = insertAsset(ctx, tx, cl, n, &billID, &jid)
		return err
	})
	return
}

// ---- pelepasan ----

func (s *Service) DisposeAsset(ctx context.Context, cl auth.Claims, id uuid.UUID, in DisposeInput) error {
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || in.Proceeds < 0 || in.Proceeds > maxMoney || (in.Proceeds > 0) != (in.AccountID != nil) {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		cur, err := lockAsset(ctx, tx, id)
		if err != nil {
			return err
		}
		if cur.Status != "active" {
			return ErrAssetLocked
		}
		var name string
		var svc time.Time
		var cost Money
		var life int
		if err := tx.QueryRow(ctx, `SELECT name, in_service_on, (cost*100)::bigint, life_months FROM fixed_assets WHERE id=$1`, id).Scan(&name, &svc, &cost, &life); err != nil {
			return err
		}
		if d.Before(cur.Acquired) {
			return ErrInvalid
		}
		// Penyusutan harus tepat sampai bulan sebelum bulan pelepasan (atau habis umur).
		want := monthIdx(d) - monthIdx(svc)
		want = min(max(want, 0), life)
		switch {
		case cur.DeprRows < want:
			return ErrAssetDeprPending
		case cur.DeprRows > want:
			return ErrAssetDeprAfter
		}
		st, err := loadAssetSettings(ctx, tx)
		if err != nil {
			return err
		}
		if in.AccountID != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class='asset')`, in.AccountID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if err := assertPeriodOpen(ctx, tx, d); err != nil {
			return err
		}
		var accum Money
		if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT (accum_after*100)::bigint FROM asset_depreciation WHERE asset_id=$1 ORDER BY period DESC LIMIT 1), 0)`, id).Scan(&accum); err != nil {
			return err
		}
		lines := []Line{{AccountID: *st.Asset, Credit: cost, Memo: name}}
		if accum > 0 {
			lines = append(lines, Line{AccountID: *st.Accum, Debit: accum, Memo: name})
		}
		if in.Proceeds > 0 {
			lines = append(lines, Line{AccountID: *in.AccountID, Debit: in.Proceeds, Memo: name})
		}
		if diff := in.Proceeds + accum - cost; diff > 0 {
			lines = append(lines, Line{AccountID: *st.GainLoss, Credit: diff, Memo: "Laba pelepasan " + name})
		} else if diff < 0 {
			lines = append(lines, Line{AccountID: *st.GainLoss, Debit: -diff, Memo: "Rugi pelepasan " + name})
		}
		num, err := nextNumber(ctx, tx, cl.Company, "asset_disposal", d.Year())
		if err != nil {
			return err
		}
		jid, err := payrollDraft(ctx, tx, cl, d, "Pelepasan aset "+name+" ("+num+")", lines)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE fixed_assets SET status='disposed', disposed_on=$2, disposal_proceeds=$3::bigint/100.0, disposal_number=$4,
			disposal_account_id=$5, disposal_journal_id=$6 WHERE id=$1`, id, d, int64(in.Proceeds), num, in.AccountID, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.dispose", "fixed_asset", id.String(), map[string]any{"number": num})
	})
}

// UndoDisposal membatalkan pelepasan selama jurnalnya masih draf.
func (s *Service) UndoDisposal(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		if _, err := lockAsset(ctx, tx, id); err != nil {
			return err
		}
		var jid *uuid.UUID
		var status string
		if err := tx.QueryRow(ctx, `SELECT status, disposal_journal_id FROM fixed_assets WHERE id=$1`, id).Scan(&status, &jid); err != nil {
			return err
		}
		if status != "disposed" {
			return ErrConflict
		}
		if err := assetJournalCheck(ctx, tx, jid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE fixed_assets SET status='active', disposed_on=NULL, disposal_proceeds=NULL, disposal_number=NULL,
			disposal_account_id=NULL, disposal_journal_id=NULL WHERE id=$1`, id); err != nil {
			return err
		}
		if err := assetJournalDelete(ctx, tx, cl, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.undispose", "fixed_asset", id.String(), nil)
	})
}

// ---- run penyusutan ----

type deprRow struct {
	asset  uuid.UUID
	amount Money
	accum  Money
}

// RunDepreciation menyusutkan semua aset aktif sampai masa `through` (YYYY-MM), masa demi masa, dalam satu transaksi.
// Satu jurnal draf per masa. Mengulang tidak menggandakan; masa yang jurnalnya sudah diposting tidak boleh ditambah baris.
func (s *Service) RunDepreciation(ctx context.Context, cl auth.Claims, through string) (periods []string, err error) {
	thr, err := periodIdx(through)
	if err != nil || thr > monthIdx(time.Now())+12 {
		return nil, ErrInvalid
	}
	periods = []string{}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		st, err := loadAssetSettings(ctx, tx)
		if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT a.id, a.in_service_on, (a.cost*100)::bigint, (a.salvage*100)::bigint, a.life_months, a.method, a.rate_bp,
			(SELECT count(*) FROM asset_depreciation d WHERE d.asset_id=a.id),
			COALESCE((SELECT (d.accum_after*100)::bigint FROM asset_depreciation d WHERE d.asset_id=a.id ORDER BY d.period DESC LIMIT 1), 0)
			FROM fixed_assets a WHERE a.status='active' ORDER BY a.number FOR UPDATE`)
		if err != nil {
			return err
		}
		byPeriod := map[int][]deprRow{}
		type rec struct {
			id            uuid.UUID
			svc           time.Time
			cost, salv    Money
			life, rate, n int
			method        string
			accum         Money
		}
		recs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v rec, err error) {
			err = r.Scan(&v.id, &v.svc, &v.cost, &v.salv, &v.life, &v.method, &v.rate, &v.n, &v.accum)
			return
		})
		if err != nil {
			return err
		}
		for _, a := range recs {
			plan, start, accum := deprSchedule(a.cost, a.salv, a.life, a.method, a.rate), monthIdx(a.svc), a.accum
			for k := a.n; k < a.life && start+k <= thr; k++ {
				accum += plan[k]
				byPeriod[start+k] = append(byPeriod[start+k], deprRow{a.id, plan[k], accum})
			}
		}
		idxs := make([]int, 0, len(byPeriod))
		for i := range byPeriod {
			idxs = append(idxs, i)
		}
		sort.Ints(idxs)
		for _, i := range idxs {
			p := idxPeriod(i)
			end, _ := periodEndDate(p)
			if err := assertPeriodOpen(ctx, tx, end); err != nil {
				return err
			}
			var runID uuid.UUID
			var jid *uuid.UUID
			switch err := tx.QueryRow(ctx, `SELECT id, journal_id FROM asset_depr_runs WHERE period=$1 FOR UPDATE`, p).Scan(&runID, &jid); {
			case errors.Is(err, pgx.ErrNoRows):
				runID = uuid.New()
				if _, err := tx.Exec(ctx, `INSERT INTO asset_depr_runs (id, company_id, period, created_by) VALUES ($1,$2,$3,$4)`, runID, cl.Company, p, cl.Account); err != nil {
					return err
				}
			case err != nil:
				return err
			default:
				if err := assetJournalCheck(ctx, tx, jid); err != nil {
					return err
				}
			}
			for _, r := range byPeriod[i] {
				if _, err := tx.Exec(ctx, `INSERT INTO asset_depreciation (company_id, asset_id, run_id, period, amount, accum_after)
					VALUES ($1,$2,$3,$4,$5::bigint/100.0,$6::bigint/100.0)`, cl.Company, r.asset, runID, p, int64(r.amount), int64(r.accum)); err != nil {
					return err
				}
			}
			var total Money
			if err := tx.QueryRow(ctx, `SELECT (COALESCE(sum(amount),0)*100)::bigint FROM asset_depreciation WHERE run_id=$1`, runID).Scan(&total); err != nil {
				return err
			}
			if total > 0 {
				lines := []Line{{AccountID: *st.Expense, Debit: total}, {AccountID: *st.Accum, Credit: total}}
				if jid == nil {
					nj, err := payrollDraft(ctx, tx, cl, end, "Penyusutan aset "+p, lines)
					if err != nil {
						return err
					}
					if _, err := tx.Exec(ctx, `UPDATE asset_depr_runs SET journal_id=$2 WHERE id=$1`, runID, nj); err != nil {
						return err
					}
				} else if err := saveLines(ctx, tx, cl.Company, *jid, lines); err != nil {
					return err
				} else if err := activity.Log(ctx, tx, cl.Company, cl.Account, "journal.update", "journal", jid.String(), map[string]any{"lines": len(lines)}); err != nil {
					return err
				}
			}
			periods = append(periods, p)
		}
		if len(periods) == 0 {
			return nil
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.depreciate", "asset_depr_run", through, map[string]any{"periods": len(periods)})
	})
	return
}

// DeleteDepreciationRun menghapus run masa TERAKHIR selama jurnalnya masih draf dan tidak ada aset terlepas yang bergantung padanya.
func (s *Service) DeleteDepreciationRun(ctx context.Context, cl auth.Claims, period string) error {
	if _, err := periodIdx(period); err != nil {
		return err
	}
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		var id uuid.UUID
		var jid *uuid.UUID
		var last string
		if err := tx.QueryRow(ctx, `SELECT id, journal_id FROM asset_depr_runs WHERE period=$1 FOR UPDATE`, period).Scan(&id, &jid); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT max(period) FROM asset_depr_runs`).Scan(&last); err != nil {
			return err
		}
		if last != period {
			return ErrAssetRunNotLast
		}
		var disposed bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM asset_depreciation d JOIN fixed_assets a ON a.id=d.asset_id WHERE d.run_id=$1 AND a.status='disposed')`, id).Scan(&disposed); err != nil {
			return err
		}
		if disposed {
			return ErrAssetLocked
		}
		if err := assetJournalCheck(ctx, tx, jid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM asset_depreciation WHERE run_id=$1`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM asset_depr_runs WHERE id=$1`, id); err != nil {
			return err
		}
		if err := assetJournalDelete(ctx, tx, cl, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.depreciate_delete", "asset_depr_run", period, nil)
	})
}

func (s *Service) DepreciationRuns(ctx context.Context, cl auth.Claims) (out []DeprRun, err error) {
	out = []DeprRun{}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, (COALESCE(sum(d.amount),0)*100)::bigint, count(d.id), r.journal_id, j.status
			FROM asset_depr_runs r LEFT JOIN asset_depreciation d ON d.run_id=r.id LEFT JOIN journals j ON j.id=r.journal_id
			GROUP BY r.period, r.journal_id, j.status ORDER BY r.period DESC`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v DeprRun, err error) {
			err = r.Scan(&v.Period, &v.Total, &v.Assets, &v.JournalID, &v.JournalStatus)
			return
		})
		return err
	})
	return
}

// ---- laporan ----

// AssetRegister: daftar aset per tanggal; aset yang belum diperoleh atau sudah dilepas pada tanggal itu tidak ikut.
func (s *Service) AssetRegister(ctx context.Context, cl auth.Claims, asOf string) (out AssetRegister, err error) {
	d, err := parseDate(asOf)
	if err != nil {
		return out, ErrInvalid
	}
	out = AssetRegister{AsOf: asOf, Assets: []Asset{}}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		list, err := loadAssets(ctx, tx, idxPeriod(monthIdx(d)), `WHERE a.acquired_on <= $2 AND (a.disposed_on IS NULL OR a.disposed_on > $2)`, d)
		if err != nil {
			return err
		}
		for _, a := range list {
			out.TotalCost += a.Cost
			out.TotalAccum += a.Accum
			out.TotalBook += a.Book
		}
		out.Assets = list
		return nil
	})
	return
}

// AssetSchedule: jadwal penyusutan satu tahun (semua aset atau satu aset). Baris tanpa run ditandai Posted=false (rencana).
func (s *Service) AssetSchedule(ctx context.Context, cl auth.Claims, year int, assetID *uuid.UUID) (out []AssetScheduleRow, err error) {
	if year < 2000 || year > 2100 {
		return nil, ErrInvalid
	}
	out = []AssetScheduleRow{}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		list, err := loadAssets(ctx, tx, "9999-12", `WHERE ($2::uuid IS NULL OR a.id = $2)`, assetID)
		if err != nil {
			return err
		}
		posted := map[string]bool{}
		rows, err := tx.Query(ctx, `SELECT asset_id::text || ':' || period FROM asset_depreciation WHERE period LIKE $1`, fmt.Sprintf("%04d-%%", year))
		if err != nil {
			return err
		}
		keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		for _, k := range keys {
			posted[k] = true
		}
		for _, a := range list {
			svc, _ := parseDate(a.InServiceOn)
			start := monthIdx(svc)
			end := start + a.LifeMonths // eksklusif
			if a.DisposedOn != nil {
				dd, _ := parseDate(*a.DisposedOn)
				end = min(end, monthIdx(dd)) // bulan pelepasan tidak disusutkan
			}
			accum := Money(0)
			for k, amt := range deprSchedule(a.Cost, a.Salvage, a.LifeMonths, a.Method, a.RateBP) {
				if start+k >= end {
					break
				}
				accum += amt
				p := idxPeriod(start + k)
				if (start+k)/12 != year {
					continue
				}
				out = append(out, AssetScheduleRow{AssetID: a.ID, Number: a.Number, Name: a.Name, Period: p, Amount: amt,
					AccumAfter: accum, BookAfter: a.Cost - accum, Posted: posted[a.ID.String()+":"+p]})
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Period < out[j].Period })
		return nil
	})
	return
}
