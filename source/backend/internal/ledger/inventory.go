package ledger

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Persediaan (W17–18). Stok = ledger pergerakan (stock_moves, hanya INSERT); stock_balances = saldo turunan yang dikunci
// per (barang, gudang) selama transaksi. Nilai: rata-rata bergerak menurut urutan pencatatan; keluar tidak boleh melebihi saldo.
// Jurnal tetap lewat postAuto di transaksi yang sama dengan dokumen asalnya (faktur/tagihan/dokumen stok).

var (
	ErrStockInsufficient = errors.New("STOCK_INSUFFICIENT")
	ErrWarehouseRequired = errors.New("STOCK_WAREHOUSE_REQUIRED")
	ErrStockReturn       = errors.New("STOCK_RETURN_EXCEEDS")
	ErrStockItem         = errors.New("STOCK_ITEM_INVALID")
	ErrBOMEmpty          = errors.New("STOCK_BOM_EMPTY")
	ErrBatchRequired     = errors.New("STOCK_BATCH_REQUIRED")
	ErrBatchInsufficient = errors.New("STOCK_BATCH_INSUFFICIENT")
)

// Dims: tiga dari empat dimensi kepemilikan (FR-IN-12); penguasaan fisik = gudang (+pengelola). nil = perusahaan sendiri.
type Dims struct {
	LegalOwner     *uuid.UUID `json:"legal_owner_id"`
	FinancialParty *uuid.UUID `json:"financial_party_id"`
	Beneficiary    *uuid.UUID `json:"beneficiary_id"`
}

func checkDims(ctx context.Context, tx pgx.Tx, d Dims) error {
	for _, p := range []*uuid.UUID{d.LegalOwner, d.FinancialParty, d.Beneficiary} {
		if p == nil {
			continue
		}
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partners WHERE id=$1)`, *p).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrInvalid
		}
	}
	return nil
}

func checkWarehouse(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM warehouses WHERE id=$1 AND active)`, id).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrInvalid
	}
	return nil
}

// qty4 = jumlah dalam satuan 1e-4.
func qty4(q float64) int64 { return int64(math.Round(q * 1e4)) }

type stockItem struct {
	Inv, Cogs uuid.UUID
	Tracking  string             // none | batch | serial
	Base      *uuid.UUID         // satuan dasar
	Fac       map[string]float64 // unit_id → faktor ke satuan dasar
	BuyPrice  Money
}

// q4 mengubah qty baris (dalam satuan baris) menjadi satuan dasar (1e-4).
func (si stockItem) q4(l SalesLineIn) (int64, error) {
	q := float64(qty4(l.Qty))
	if l.UnitID != nil && (si.Base == nil || *l.UnitID != *si.Base) {
		f, ok := si.Fac[l.UnitID.String()]
		if !ok || f <= 0 {
			return 0, ErrInvalid
		}
		q = math.Round(q * f)
	}
	if q < 1 || q > 1e13 {
		return 0, ErrInvalid
	}
	return int64(q), nil
}

// stockItems: barang bertanda stok di antara baris (FK tidak tunduk RLS: SELECT di bawah RLS).
func stockItems(ctx context.Context, tx pgx.Tx, lines []SalesLineIn) (map[uuid.UUID]stockItem, error) {
	out := map[uuid.UUID]stockItem{}
	var ids []uuid.UUID
	for _, l := range lines {
		if l.ItemID != nil {
			ids = append(ids, *l.ItemID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT i.id, i.inventory_account_id, i.cogs_account_id, i.tracking, i.unit_id, (i.buy_price*100)::bigint,
		COALESCE((SELECT jsonb_object_agg(u.unit_id::text, u.factor::float8) FROM item_units u WHERE u.item_id = i.id), '{}'::jsonb)
		FROM items i WHERE i.id = ANY($1) AND i.track_stock`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var si stockItem
		if err := rows.Scan(&id, &si.Inv, &si.Cogs, &si.Tracking, &si.Base, &si.BuyPrice, &si.Fac); err != nil {
			return nil, err
		}
		out[id] = si
	}
	return out, rows.Err()
}

// stockLineOrder: indeks baris bertanda stok, diurutkan menurut barang agar penguncian saldo konsisten (tanpa deadlock).
func stockLineOrder(lines []SalesLineIn, stock map[uuid.UUID]stockItem) []int {
	var idx []int
	for i, l := range lines {
		if l.ItemID != nil {
			if _, ok := stock[*l.ItemID]; ok {
				idx = append(idx, i)
			}
		}
	}
	sort.SliceStable(idx, func(a, b int) bool { return lines[idx[a]].ItemID.String() < lines[idx[b]].ItemID.String() })
	return idx
}

// acctSum menjumlahkan nilai per akun dengan urutan tetap (jurnal deterministik).
type acctSum struct {
	ids []uuid.UUID
	m   map[uuid.UUID]Money
}

func (a *acctSum) add(id uuid.UUID, v Money) {
	if a.m == nil {
		a.m = map[uuid.UUID]Money{}
	}
	if _, ok := a.m[id]; !ok {
		a.ids = append(a.ids, id)
	}
	a.m[id] += v
}

// signedLine: nilai positif = debit, negatif = kredit; nol = tidak ada baris.
func signedLine(acct uuid.UUID, v Money) (Line, bool) {
	switch {
	case v > 0:
		return Line{AccountID: acct, Debit: v}, true
	case v < 0:
		return Line{AccountID: acct, Credit: -v}, true
	}
	return Line{}, false
}

// ---- Pengaturan persediaan ----

type InventorySettings struct {
	Valuation     string     `json:"valuation"` // average | fifo
	AllowNegative bool       `json:"allow_negative"`
	ConsignAcct   *uuid.UUID `json:"consign_account_id"`
}

var ErrInventorySettings = errors.New("INVENTORY_SETTINGS_INCOMPLETE")

func loadInvSettings(ctx context.Context, tx pgx.Tx) (v InventorySettings, err error) {
	v.Valuation = "average"
	e := tx.QueryRow(ctx, `SELECT valuation, allow_negative, consign_account_id FROM inventory_settings`).Scan(&v.Valuation, &v.AllowNegative, &v.ConsignAcct)
	if errors.Is(e, pgx.ErrNoRows) {
		e = nil
	}
	return v, e
}

func (s *Service) InventorySettings(ctx context.Context, cl auth.Claims) (v InventorySettings, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		var e error
		v, e = loadInvSettings(ctx, tx)
		return e
	})
	return
}

func (s *Service) SaveInventorySettings(ctx context.Context, cl auth.Claims, in InventorySettings) error {
	if (in.Valuation != "average" && in.Valuation != "fifo") || (in.AllowNegative && in.Valuation != "average") {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		cur, err := loadInvSettings(ctx, tx)
		if err != nil {
			return err
		}
		if cur.Valuation != in.Valuation {
			// metode nilai hanya boleh diganti sebelum ada pergerakan stok
			var used bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM stock_moves)`).Scan(&used); err != nil {
				return err
			}
			if used {
				return ErrInUse
			}
		}
		if in.ConsignAcct != nil {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class='liability')`, in.ConsignAcct).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO inventory_settings (company_id, valuation, allow_negative, consign_account_id) VALUES ($1,$2,$3,$4)
			ON CONFLICT (company_id) DO UPDATE SET valuation=$2, allow_negative=$3, consign_account_id=$4, updated_at=now()`, cl.Company, in.Valuation, in.AllowNegative, in.ConsignAcct); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "inventory.settings", "inventory_settings", cl.Company.String(), map[string]any{"valuation": in.Valuation, "allow_negative": in.AllowNegative})
	})
}

// ---- Ledger ----

type moveIn struct {
	Item, Warehouse uuid.UUID
	Date            time.Time
	Kind            string
	Q4              int64 // bertanda (+ masuk, − keluar)
	Value           Money // masuk: biaya total; keluar: dipakai bila Fixed (hanya metode rata-rata)
	Fixed           bool  // keluar dengan nilai tetap (retur atas biaya asal)
	SrcType         string
	SrcID           uuid.UUID
	Dims            Dims
	Consignor       *uuid.UUID // stok titipan milik pemilik ini (nil = milik sendiri)
	Batch           string
	Expiry          *time.Time
	Ref             Money // penjualan konsinyasi: pendapatan baris
	Memo            string
}

const ownerKeySQL = `COALESCE($3::uuid, '00000000-0000-0000-0000-000000000000'::uuid)`

// lockBalance memastikan baris saldo ada lalu menguncinya; mengembalikan qty (1e-4) dan nilai (sen).
func lockBalance(ctx context.Context, tx pgx.Tx, company, item, wh uuid.UUID, consignor *uuid.UUID) (q int64, v Money, err error) {
	if _, err = tx.Exec(ctx, `INSERT INTO stock_balances (company_id, item_id, warehouse_id, consignor_id) VALUES ($1,$2,$4,$3) ON CONFLICT DO NOTHING`, company, item, consignor, wh); err != nil {
		return
	}
	err = tx.QueryRow(ctx, `SELECT (qty*10000)::bigint, (value*100)::bigint FROM stock_balances WHERE item_id=$1 AND warehouse_id=$2 AND owner_key = `+ownerKeySQL+` FOR UPDATE`, item, wh, consignor).Scan(&q, &v)
	return
}

// batchQty: saldo satu batch (satuan 1e-4); 0 bila belum ada.
func batchQty(ctx context.Context, tx pgx.Tx, item, wh uuid.UUID, batch string) (q int64, exp *time.Time, err error) {
	e := tx.QueryRow(ctx, `SELECT (qty*10000)::bigint, expiry FROM stock_batches WHERE item_id=$1 AND warehouse_id=$2 AND batch_no=$3`, item, wh, batch).Scan(&q, &exp)
	if errors.Is(e, pgx.ErrNoRows) {
		e = nil
	}
	return q, exp, e
}

// applyBatch memperbarui saldo batch/seri barang yang dilacak. Seri = batch dengan jumlah tepat 1.
func applyBatch(ctx context.Context, tx pgx.Tx, cl auth.Claims, m moveIn, tracking string) error {
	if tracking == "none" {
		return nil
	}
	if m.Batch == "" || len(m.Batch) > 60 {
		return ErrBatchRequired
	}
	if _, err := tx.Exec(ctx, `INSERT INTO stock_batches (company_id, item_id, warehouse_id, batch_no, expiry) VALUES ($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`,
		cl.Company, m.Item, m.Warehouse, m.Batch, m.Expiry); err != nil {
		return err
	}
	var cur int64
	if err := tx.QueryRow(ctx, `SELECT (qty*10000)::bigint FROM stock_batches WHERE item_id=$1 AND warehouse_id=$2 AND batch_no=$3 FOR UPDATE`, m.Item, m.Warehouse, m.Batch).Scan(&cur); err != nil {
		return err
	}
	if tracking == "serial" && (m.Q4 != 10000 && m.Q4 != -10000 || m.Q4 > 0 && cur > 0) {
		return ErrBatchInsufficient
	}
	if cur+m.Q4 < 0 {
		return ErrBatchInsufficient
	}
	_, err := tx.Exec(ctx, `UPDATE stock_batches SET qty = $4::bigint/10000.0, expiry = COALESCE($5::date, expiry) WHERE item_id=$1 AND warehouse_id=$2 AND batch_no=$3`,
		m.Item, m.Warehouse, m.Batch, cur+m.Q4, m.Expiry)
	return err
}

// consumeLayers mengeluarkan qty dari lapisan FIFO tertua; mengembalikan nilai yang keluar.
func consumeLayers(ctx context.Context, tx pgx.Tx, item, wh uuid.UUID, consignor *uuid.UUID, out int64) (Money, error) {
	rows, err := tx.Query(ctx, `SELECT id, (qty*10000)::bigint, (value*100)::bigint FROM stock_layers
		WHERE item_id=$1 AND warehouse_id=$2 AND consignor_id IS NOT DISTINCT FROM $3 ORDER BY seq FOR UPDATE`, item, wh, consignor)
	if err != nil {
		return 0, err
	}
	type layer struct {
		id   uuid.UUID
		q, v int64
	}
	var ls []layer
	for rows.Next() {
		var l layer
		if err := rows.Scan(&l.id, &l.q, &l.v); err != nil {
			rows.Close()
			return 0, err
		}
		ls = append(ls, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var total int64
	for _, l := range ls {
		if out == 0 {
			break
		}
		take := min(l.q, out)
		v := l.v
		if take < l.q {
			v = int64(muldiv(l.q, l.v, take))
			if _, err := tx.Exec(ctx, `UPDATE stock_layers SET qty=$2::bigint/10000.0, value=$3::bigint/100.0 WHERE id=$1`, l.id, l.q-take, l.v-v); err != nil {
				return 0, err
			}
		} else if _, err := tx.Exec(ctx, `DELETE FROM stock_layers WHERE id=$1`, l.id); err != nil {
			return 0, err
		}
		total += v
		out -= take
	}
	if out != 0 {
		return 0, errors.New("stock layers inconsistent with balance")
	}
	return Money(total), nil
}

// applyMove mencatat satu pergerakan dan memperbarui saldo (+ lapisan FIFO / batch); mengembalikan nilai absolut yang dipindahkan.
func applyMove(ctx context.Context, tx pgx.Tx, cl auth.Claims, m moveIn) (Money, error) {
	if m.Q4 == 0 {
		return 0, ErrInvalid
	}
	set, err := loadInvSettings(ctx, tx)
	if err != nil {
		return 0, err
	}
	var tracking string
	var buy Money
	if err := tx.QueryRow(ctx, `SELECT tracking, (buy_price*100)::bigint FROM items WHERE id=$1`, m.Item).Scan(&tracking, &buy); err != nil {
		return 0, err
	}
	bq, bv, err := lockBalance(ctx, tx, cl.Company, m.Item, m.Warehouse, m.Consignor)
	if err != nil {
		return 0, err
	}
	if err := applyBatch(ctx, tx, cl, m, tracking); err != nil {
		return 0, err
	}
	fifo := set.Valuation == "fifo"
	var val Money // bertanda
	if m.Q4 > 0 {
		if m.Value < 0 {
			return 0, ErrInvalid
		}
		val = m.Value
		if fifo {
			if _, err := tx.Exec(ctx, `INSERT INTO stock_layers (company_id, item_id, warehouse_id, consignor_id, qty, value) VALUES ($1,$2,$3,$4,$5::bigint/10000.0,$6::bigint/100.0)`,
				cl.Company, m.Item, m.Warehouse, m.Consignor, m.Q4, int64(val)); err != nil {
				return 0, err
			}
		}
	} else {
		out := -m.Q4
		switch {
		case fifo:
			if out > bq {
				return 0, ErrStockInsufficient
			}
			if val, err = consumeLayers(ctx, tx, m.Item, m.Warehouse, m.Consignor, out); err != nil {
				return 0, err
			}
		case out <= bq:
			switch {
			case out == bq:
				val = bv // habiskan saldo: tidak menyisakan nilai tanpa qty
			case m.Fixed:
				val = min(m.Value, bv)
			default:
				val = muldiv(bq, int64(max(bv, 0)), out)
			}
		case !set.AllowNegative:
			return 0, ErrStockInsufficient
		default:
			// stok minus diizinkan: bagian yang ada pada rata-rata, selisihnya pada biaya rata-rata terakhir (atau harga beli bila saldo kosong)
			avail, availVal, unit := int64(0), Money(0), buy
			if bq > 0 {
				avail, availVal, unit = bq, bv, muldiv(bq, int64(max(bv, 0)), 10000)
			}
			val = availVal + muldiv(10000, out-avail, int64(unit))
		}
		val = -val
	}
	nq, nv := bq+m.Q4, bv+val
	if _, err := tx.Exec(ctx, `UPDATE stock_balances SET qty=$4::bigint/10000.0, value=$5::bigint/100.0 WHERE item_id=$1 AND warehouse_id=$2 AND owner_key = `+ownerKeySQL, m.Item, m.Warehouse, m.Consignor, nq, int64(nv)); err != nil {
		return 0, err
	}
	var ref *int64
	if m.Ref != 0 {
		r := int64(m.Ref)
		ref = &r
	}
	if _, err := tx.Exec(ctx, `INSERT INTO stock_moves (company_id, item_id, warehouse_id, move_date, kind, qty, value, source_type, source_id, legal_owner_id, financial_party_id, beneficiary_id, memo, created_by, consignor_id, batch_no, expiry, amount_ref)
		VALUES ($1,$2,$3,$4,$5,$6::bigint/10000.0,$7::bigint/100.0,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::bigint/100.0)`,
		cl.Company, m.Item, m.Warehouse, m.Date, m.Kind, m.Q4, int64(val), m.SrcType, m.SrcID, m.Dims.LegalOwner, m.Dims.FinancialParty, m.Dims.Beneficiary, m.Memo, cl.Account, m.Consignor, m.Batch, m.Expiry, ref); err != nil {
		return 0, err
	}
	if val < 0 {
		val = -val
	}
	return val, nil
}

// returnValue: nilai retur = bagian proporsional dari biaya dokumen asal (sisa terakhir menyerap pembulatan).
// refTable/refCol hanya konstanta dari pemanggil.
func returnValue(ctx context.Context, tx pgx.Tx, item uuid.UUID, q4 int64, consignor *uuid.UUID, retType, refTable, refCol string, ref uuid.UUID) (Money, error) {
	var oq, ov, rq, rv int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(abs(qty)*10000),0)::bigint, COALESCE(sum(abs(value)*100),0)::bigint FROM stock_moves
		WHERE source_id=$1 AND item_id=$2 AND consignor_id IS NOT DISTINCT FROM $3`, ref, item, consignor).Scan(&oq, &ov); err != nil {
		return 0, err
	}
	if err := tx.QueryRow(ctx, `SELECT COALESCE(sum(abs(qty)*10000),0)::bigint, COALESCE(sum(abs(value)*100),0)::bigint FROM stock_moves
		WHERE source_type=$3 AND item_id=$2 AND consignor_id IS NOT DISTINCT FROM $4 AND source_id IN (SELECT id FROM `+refTable+` WHERE `+refCol+`=$1)`, ref, item, retType, consignor).Scan(&rq, &rv); err != nil {
		return 0, err
	}
	rest := oq - rq
	if oq == 0 || q4 > rest {
		return 0, ErrStockReturn
	}
	if q4 == rest {
		return Money(ov - rv), nil
	}
	return muldiv(oq, ov, q4), nil
}

// ---- Gudang ----

type Warehouse struct {
	ID      uuid.UUID `json:"id"`
	Code    string    `json:"code"`
	Name    string    `json:"name"`
	Manager string    `json:"manager"`
	Active  bool      `json:"active"`
}

type WarehouseInput struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Manager string `json:"manager"`
	Active  *bool  `json:"active"`
}

func (s *Service) Warehouses(ctx context.Context, cl auth.Claims) (out []Warehouse, err error) {
	err = s.co.Do(ctx, cl, "company", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name, manager, active FROM warehouses ORDER BY code`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Warehouse])
		return err
	})
	if out == nil {
		out = []Warehouse{}
	}
	return
}

func (s *Service) SaveWarehouse(ctx context.Context, cl auth.Claims, id *uuid.UUID, in WarehouseInput) (uuid.UUID, error) {
	var ok1, ok2 bool
	in.Code, ok1 = clean(in.Code, 20)
	in.Name, ok2 = clean(in.Name, 100)
	in.Manager = strings.TrimSpace(in.Manager)
	if !ok1 || !ok2 || len(in.Manager) > 100 {
		return uuid.Nil, ErrInvalid
	}
	return s.save(ctx, cl, id, "warehouse", in.Code,
		`INSERT INTO warehouses (id, company_id, code, name, manager, active) VALUES ($1,$2,$3,$4,$5,$6)`,
		`UPDATE warehouses SET code=$3, name=$4, manager=$5, active=$6 WHERE id=$1 AND company_id=$2`,
		in.Code, in.Name, in.Manager, in.Active == nil || *in.Active)
}

func (s *Service) DeleteWarehouse(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.remove(ctx, cl, id, "company", "warehouse", `DELETE FROM warehouses WHERE id=$1`)
}

// itemRevenue: akun pendapatan khusus barang (hanya barang yang mengaturnya).
func itemRevenue(ctx context.Context, tx pgx.Tx, lines []SalesLineIn) (map[uuid.UUID]uuid.UUID, error) {
	out := map[uuid.UUID]uuid.UUID{}
	var ids []uuid.UUID
	for _, l := range lines {
		if l.ItemID != nil {
			ids = append(ids, *l.ItemID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `SELECT id, revenue_account_id FROM items WHERE id = ANY($1) AND revenue_account_id IS NOT NULL`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, a uuid.UUID
		if err := rows.Scan(&id, &a); err != nil {
			return nil, err
		}
		out[id] = a
	}
	return out, rows.Err()
}
