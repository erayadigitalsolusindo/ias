package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Persediaan lanjutan: FIFO, stok minus, batch/seri, konversi satuan, BOM/rakitan, konsinyasi, penerimaan dari pemilik.
func TestW17Advanced(t *testing.T) {
	appDSN, ownerDSN := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_DATABASE_OWNER_URL")
	if appDSN == "" || ownerDSN == "" {
		t.Skip("TEST_DATABASE_URL / TEST_DATABASE_OWNER_URL not set")
	}
	ctx := context.Background()
	if err := db.Migrate(ctx, ownerDSN); err != nil {
		t.Fatal(err)
	}
	pool, err := db.Connect(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cfg := config.Config{SecretKey: make([]byte, 32), WebBaseURL: "http://x"}
	as := auth.New(pool, nopMail{}, cfg)
	cs := company.New(pool, as, nopMail{}, cfg)
	svc := New(cs)
	sfx := time.Now().Format("150405.000000")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is := func(got, want error, msg string) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Fatalf("%s: got %v want %v", msg, got, want)
		}
	}
	eq := func(got, want Money, msg string) {
		t.Helper()
		if got != want {
			t.Fatalf("%s: got %s want %s", msg, got, want)
		}
	}
	type env struct {
		cl            auth.Claims
		code          map[string]uuid.UUID
		sup, cust, wh uuid.UUID
		day           func(string) string
		bal           func(uuid.UUID) Money
		bill          func(item uuid.UUID, qty float64, price Money, mod func(*SalesLineIn)) (uuid.UUID, error)
		sale          func(item uuid.UUID, qty float64, price Money, mod func(*SalesLineIn)) (uuid.UUID, error)
		item          func(code string, mod func(*ItemInput)) uuid.UUID
		bq            func(item uuid.UUID) (float64, Money) // saldo milik sendiri
	}
	mk := func(name string) env {
		var e env
		tk, err := as.LoginEraya(ctx, "http://test", "w17"+name+sfx, "w17"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W17 " + name})
		must(err)
		e.cl, _ = as.ParseAccess(access)
		must(svc.ApplyTemplate(ctx, e.cl, "dagang"))
		e.code = map[string]uuid.UUID{}
		l, _ := svc.Accounts(ctx, e.cl)
		for _, x := range l {
			e.code[x.Code] = x.ID
		}
		ps, _ := svc.Periods(ctx, e.cl)
		e.day = func(d string) string { return ps[0].Start[:8] + d }
		e.sup, _ = svc.CreatePartner(ctx, e.cl, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok"})
		e.cust, _ = svc.CreatePartner(ctx, e.cl, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
		ap, exp, ar, rev := e.code["2101"], e.code["5102"], e.code["1201"], e.code["4102"]
		must(svc.SavePurchaseSettings(ctx, e.cl, PurchaseSettings{AP: &ap, Expense: &exp, TermDays: 30}))
		must(svc.SaveSalesSettings(ctx, e.cl, SalesSettings{AR: &ar, Revenue: &rev, TermDays: 30}))
		e.wh, err = svc.SaveWarehouse(ctx, e.cl, nil, WarehouseInput{Code: "G1", Name: "Gudang"})
		must(err)
		e.bal = func(acc uuid.UUID) (v Money) {
			must(db.WithCompany(ctx, pool, e.cl.Company, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, acc).Scan(&v)
			}))
			return
		}
		e.bq = func(item uuid.UUID) (q float64, v Money) {
			must(db.WithCompany(ctx, pool, e.cl.Company, func(tx pgx.Tx) error {
				return tx.QueryRow(ctx, `SELECT COALESCE(sum(qty),0)::float8, COALESCE(sum((value*100)::bigint),0) FROM stock_balances WHERE item_id=$1 AND consignor_id IS NULL`, item).Scan(&q, &v)
			}))
			return
		}
		e.item = func(code string, mod func(*ItemInput)) uuid.UUID {
			inv, cg := e.code["1301"], e.code["5101"]
			in := ItemInput{Code: code, Name: code, Kind: "goods", TrackStock: true, InvAcct: &inv, CogsAcct: &cg}
			if mod != nil {
				mod(&in)
			}
			id, err := svc.SaveItem(ctx, e.cl, nil, in)
			must(err)
			return id
		}
		e.bill = func(item uuid.UUID, qty float64, price Money, mod func(*SalesLineIn)) (uuid.UUID, error) {
			l := SalesLineIn{ItemID: &item, Description: "x", Qty: qty, Price: price}
			if mod != nil {
				mod(&l)
			}
			return svc.CreateBill(ctx, e.cl, BillInput{SupplierID: e.sup, Date: e.day("05"), WarehouseID: &e.wh, Lines: []SalesLineIn{l}})
		}
		e.sale = func(item uuid.UUID, qty float64, price Money, mod func(*SalesLineIn)) (uuid.UUID, error) {
			l := SalesLineIn{ItemID: &item, Description: "x", Qty: qty, Price: price}
			if mod != nil {
				mod(&l)
			}
			return svc.CreateInvoice(ctx, e.cl, InvoiceInput{CustomerID: e.cust, Date: e.day("10"), WarehouseID: &e.wh, Lines: []SalesLineIn{l}})
		}
		return e
	}
	recon := func(e env) {
		t.Helper()
		r, err := svc.StockValue(ctx, e.cl, e.day("28"), "")
		must(err)
		for _, x := range r.Recon {
			if x.Diff != 0 {
				t.Fatalf("rekonsiliasi buku besar: %+v", x)
			}
		}
	}

	// ---- FIFO
	f := mk("fifo")
	is(svc.SaveInventorySettings(ctx, f.cl, InventorySettings{Valuation: "fifo", AllowNegative: true}), ErrInvalid, "minus + fifo")
	must(svc.SaveInventorySettings(ctx, f.cl, InventorySettings{Valuation: "fifo"}))
	fx := f.item("FX", nil)
	_, err = f.bill(fx, 10, 100_00, nil)
	must(err)
	_, err = f.bill(fx, 10, 200_00, nil)
	must(err)
	_, err = f.sale(fx, 15, 500_00, nil)
	must(err)
	eq(f.bal(f.code["5101"]), 2_000_00, "HPP FIFO: 10×100 + 5×200")
	q, v := f.bq(fx)
	eq(v, 1_000_00, "nilai sisa FIFO")
	if q != 5 {
		t.Fatalf("qty %v", q)
	}
	_, err = f.sale(fx, 6, 500_00, nil)
	is(err, ErrStockInsufficient, "FIFO tidak minus")
	is(svc.SaveInventorySettings(ctx, f.cl, InventorySettings{Valuation: "average"}), ErrInUse, "ganti metode setelah ada stok")
	recon(f)

	// ---- stok minus
	n := mk("neg")
	nx := n.item("NX", func(i *ItemInput) { i.BuyPrice = 50_00 })
	_, err = n.sale(nx, 3, 100_00, nil)
	is(err, ErrStockInsufficient, "minus tidak diizinkan")
	must(svc.SaveInventorySettings(ctx, n.cl, InventorySettings{Valuation: "average", AllowNegative: true}))
	_, err = n.sale(nx, 3, 100_00, nil)
	must(err)
	eq(n.bal(n.code["5101"]), 150_00, "HPP minus pada harga beli")
	q, v = n.bq(nx)
	if q != -3 || v != -150_00 {
		t.Fatalf("saldo minus %v/%s", q, v)
	}
	_, err = n.bill(nx, 5, 60_00, nil)
	must(err)
	q, v = n.bq(nx)
	if q != 2 || v != 150_00 {
		t.Fatalf("saldo setelah beli %v/%s", q, v)
	}
	_, err = n.sale(nx, 2, 100_00, nil)
	must(err)
	q, v = n.bq(nx)
	if q != 0 || v != 0 {
		t.Fatalf("saldo akhir %v/%s", q, v)
	}
	recon(n)

	// ---- batch & seri
	b := mk("batch")
	bx := b.item("BX", func(i *ItemInput) { i.Tracking = "batch" })
	sx := b.item("SX", func(i *ItemInput) { i.Tracking = "serial" })
	_, err = b.bill(bx, 10, 10_00, nil)
	is(err, ErrBatchRequired, "batch wajib")
	_, err = b.bill(bx, 10, 10_00, func(l *SalesLineIn) { l.BatchNo, l.Expiry = "L1", b.day("28") })
	must(err)
	_, err = b.bill(bx, 5, 10_00, func(l *SalesLineIn) { l.BatchNo = "L2" })
	must(err)
	_, err = b.sale(bx, 4, 20_00, func(l *SalesLineIn) { l.BatchNo = "L1" })
	must(err)
	_, err = b.sale(bx, 7, 20_00, func(l *SalesLineIn) { l.BatchNo = "L1" })
	is(err, ErrBatchInsufficient, "batch kurang walau stok total cukup")
	_, err = b.sale(bx, 1, 20_00, func(l *SalesLineIn) { l.BatchNo = "NONE" })
	is(err, ErrBatchInsufficient, "batch tak dikenal")
	_, err = b.bill(sx, 2, 10_00, func(l *SalesLineIn) { l.BatchNo = "SN1" })
	is(err, ErrBatchInsufficient, "seri harus tepat 1")
	_, err = b.bill(sx, 1, 10_00, func(l *SalesLineIn) { l.BatchNo = "SN1" })
	must(err)
	_, err = b.bill(sx, 1, 10_00, func(l *SalesLineIn) { l.BatchNo = "SN1" })
	is(err, ErrBatchInsufficient, "nomor seri ganda")
	_, err = b.sale(sx, 1, 30_00, func(l *SalesLineIn) { l.BatchNo = "SN1" })
	must(err)
	_, err = b.sale(sx, 1, 30_00, func(l *SalesLineIn) { l.BatchNo = "SN1" })
	is(err, ErrBatchInsufficient, "seri sudah terjual")
	// opname per batch: L2 sistem 5, hitung 4 → selisih −1
	diff := b.code["5105"]
	_, err = svc.CreateStockDoc(ctx, b.cl, "opname", StockDocInput{Date: b.day("15"), WarehouseID: b.wh, OffsetAccountID: &diff, Lines: []StockLineIn{{ItemID: bx, Qty: 4}}})
	is(err, ErrBatchRequired, "opname tanpa batch")
	_, err = svc.CreateStockDoc(ctx, b.cl, "opname", StockDocInput{Date: b.day("15"), WarehouseID: b.wh, OffsetAccountID: &diff, Lines: []StockLineIn{{ItemID: bx, Qty: 4, BatchNo: "L2"}}})
	must(err)
	q, _ = b.bq(bx)
	if q != 6+4 {
		t.Fatalf("qty BX %v", q)
	}
	_, err = svc.SaveItem(ctx, b.cl, &bx, ItemInput{Code: "BX", Name: "BX", Kind: "goods", TrackStock: true, InvAcct: ptr(b.code["1301"]), CogsAcct: ptr(b.code["5101"]), Tracking: "none"})
	is(err, ErrInUse, "ubah pelacakan batch setelah bergerak")
	recon(b)

	// ---- konversi satuan & BOM
	u := mk("unit")
	pcs, _ := svc.SaveUnit(ctx, u.cl, nil, UnitInput{Code: "pcs", Name: "Pieces"})
	box, _ := svc.SaveUnit(ctx, u.cl, nil, UnitInput{Code: "box", Name: "Box"})
	other, _ := svc.SaveUnit(ctx, u.cl, nil, UnitInput{Code: "kg", Name: "Kilo"})
	ux := u.item("UX", func(i *ItemInput) { i.UnitID = &pcs })
	must(svc.SetItemUnits(ctx, u.cl, ux, []ItemUnit{{UnitID: box, Factor: 12}}))
	is(svc.SetItemUnits(ctx, u.cl, ux, []ItemUnit{{UnitID: pcs, Factor: 2}}), ErrInvalid, "satuan dasar tak boleh dikonversi")
	_, err = u.bill(ux, 2, 120_00, func(l *SalesLineIn) { l.UnitID = &box })
	must(err)
	q, v = u.bq(ux)
	if q != 24 || v != 240_00 {
		t.Fatalf("konversi beli %v/%s", q, v)
	}
	_, err = u.sale(ux, 1, 200_00, func(l *SalesLineIn) { l.UnitID = &box })
	must(err)
	eq(u.bal(u.code["5101"]), 120_00, "HPP 12 pcs")
	_, err = u.sale(ux, 1, 200_00, func(l *SalesLineIn) { l.UnitID = &other })
	is(err, ErrInvalid, "satuan tanpa konversi")
	items, err := svc.Items(ctx, u.cl, MasterFilter{}, &Page{})
	must(err)
	if len(items) != 1 || len(items[0].Units) != 1 || items[0].Units[0].Factor != 12 {
		t.Fatalf("item memuat konversi: %+v", items)
	}
	// BOM: 1 P = 2 C1 + 1 C2
	p, c1, c2 := u.item("P", nil), u.item("C1", nil), u.item("C2", nil)
	_, err = svc.CreateStockDoc(ctx, u.cl, "assembly", StockDocInput{Date: u.day("12"), WarehouseID: u.wh, Lines: []StockLineIn{{ItemID: p, Qty: 1}}})
	is(err, ErrBOMEmpty, "BOM kosong")
	is(svc.SetBOM(ctx, u.cl, p, []BOMLine{{ComponentID: p, Qty: 1}}), ErrInvalid, "komponen = induk")
	must(svc.SetBOM(ctx, u.cl, p, []BOMLine{{ComponentID: c1, Qty: 2}, {ComponentID: c2, Qty: 1}}))
	_, err = u.bill(c1, 10, 10_00, nil)
	must(err)
	_, err = u.bill(c2, 5, 20_00, nil)
	must(err)
	_, err = svc.CreateStockDoc(ctx, u.cl, "assembly", StockDocInput{Date: u.day("12"), WarehouseID: u.wh, Lines: []StockLineIn{{ItemID: p, Qty: 6}}})
	is(err, ErrStockInsufficient, "komponen kurang")
	_, err = svc.CreateStockDoc(ctx, u.cl, "assembly", StockDocInput{Date: u.day("12"), WarehouseID: u.wh, Lines: []StockLineIn{{ItemID: p, Qty: 3}}})
	must(err)
	q, v = u.bq(p)
	if q != 3 || v != 120_00 {
		t.Fatalf("hasil rakitan %v/%s", q, v)
	}
	q, v = u.bq(c1)
	if q != 4 || v != 40_00 {
		t.Fatalf("sisa C1 %v/%s", q, v)
	}
	recon(u)

	// ---- konsinyasi & penerimaan dari pemilik
	k := mk("consign")
	owner, _ := svc.CreatePartner(ctx, k.cl, PartnerInput{Kind: "supplier", Code: "OWN", Name: "Pemilik"})
	kx := k.item("KX", nil)
	payable, cash := k.code["2303"], k.code["1101"]
	_, err = svc.CreateStockDoc(ctx, k.cl, "consign_in", StockDocInput{Date: k.day("05"), WarehouseID: k.wh, PartnerID: &owner, Lines: []StockLineIn{{ItemID: kx, Qty: 10, UnitCost: 80_00}}})
	must(err)
	eq(k.bal(k.code["1301"]), 0, "titipan tidak menambah persediaan buku besar")
	if q, _ := k.bq(kx); q != 0 {
		t.Fatalf("stok sendiri harus 0: %v", q)
	}
	cons := func(l *SalesLineIn) { l.ConsignorID = &owner }
	_, err = k.sale(kx, 1, 100_00, cons)
	is(err, ErrInventorySettings, "akun hutang konsinyasi belum diatur")
	is(svc.SaveInventorySettings(ctx, k.cl, InventorySettings{Valuation: "average", ConsignAcct: ptr(k.code["4101"])}), ErrAccountInvalid, "akun hutang harus kewajiban")
	must(svc.SaveInventorySettings(ctx, k.cl, InventorySettings{Valuation: "average", ConsignAcct: &payable}))
	_, err = k.sale(kx, 1, 100_00, nil)
	is(err, ErrStockInsufficient, "stok sendiri kosong")
	inv1, err := k.sale(kx, 4, 100_00, cons)
	must(err)
	eq(k.bal(payable), -320_00, "hutang konsinyasi")
	eq(k.bal(k.code["5101"]), 0, "tanpa HPP")
	eq(k.bal(k.code["4102"]), -80_00, "pendapatan = komisi")
	cn, err := svc.CreateCreditNote(ctx, k.cl, InvoiceInput{CustomerID: k.cust, Date: k.day("11"), WarehouseID: &k.wh, RefInvoiceID: &inv1, Lines: []SalesLineIn{{ItemID: &kx, Description: "x", Qty: 1, Price: 100_00, ConsignorID: &owner}}})
	must(err)
	_ = cn
	eq(k.bal(payable), -240_00, "hutang setelah retur")
	rows, err := svc.ConsignmentReport(ctx, k.cl, k.day("28"))
	must(err)
	if len(rows) != 1 || rows[0].StockQty != 7 || rows[0].SoldQty != 3 || rows[0].Revenue != 300_00 || rows[0].Share != 240_00 || rows[0].Commission != 60_00 || rows[0].Payable != 240_00 {
		t.Fatalf("laporan konsinyasi: %+v", rows)
	}
	_, err = svc.PayConsignor(ctx, k.cl, SettlementInput{Date: k.day("20"), PartnerID: owner, CashAccountID: cash, Amount: 300_00})
	is(err, ErrOverAllocated, "setoran melebihi hutang")
	_, err = svc.PayConsignor(ctx, k.cl, SettlementInput{Date: k.day("20"), PartnerID: owner, CashAccountID: cash, Amount: 100_00})
	must(err)
	eq(k.bal(payable), -140_00, "hutang setelah setoran")
	_, err = svc.CreateStockDoc(ctx, k.cl, "consign_return", StockDocInput{Date: k.day("21"), WarehouseID: k.wh, PartnerID: &owner, Lines: []StockLineIn{{ItemID: kx, Qty: 8}}})
	is(err, ErrStockInsufficient, "retur ke pemilik melebihi stok")
	_, err = svc.CreateStockDoc(ctx, k.cl, "consign_return", StockDocInput{Date: k.day("21"), WarehouseID: k.wh, PartnerID: &owner, Lines: []StockLineIn{{ItemID: kx, Qty: 2}}})
	must(err)
	rows, _ = svc.ConsignmentReport(ctx, k.cl, k.day("28"))
	if rows[0].StockQty != 5 || rows[0].Payable != 140_00 {
		t.Fatalf("laporan akhir: %+v", rows[0])
	}
	card, err := svc.StockCard(ctx, k.cl, kx, nil, owner.String(), k.day("01"), k.day("28"), &Page{})
	must(err)
	if card.CloseQty != 5 {
		t.Fatalf("kartu stok titipan: %+v", card.CloseQty)
	}
	card, _ = svc.StockCard(ctx, k.cl, kx, nil, "", k.day("01"), k.day("28"), &Page{})
	if len(card.Rows) != 0 {
		t.Fatal("kartu stok milik sendiri tak memuat titipan")
	}
	// penerimaan dari pemilik: hutang (kewajiban) atau modal (ekuitas)
	rx := k.item("RX", nil)
	rcpt := func(treat string, acct uuid.UUID) error {
		_, err := svc.CreateStockDoc(ctx, k.cl, "owner_receipt", StockDocInput{Date: k.day("22"), WarehouseID: k.wh, PartnerID: &owner, Treatment: treat, OffsetAccountID: &acct, Lines: []StockLineIn{{ItemID: rx, Qty: 5, UnitCost: 40_00}}})
		return err
	}
	is(rcpt("debt", k.code["3101"]), ErrAccountInvalid, "hutang harus akun kewajiban")
	is(rcpt("equity", payable), ErrAccountInvalid, "modal harus akun ekuitas")
	must(rcpt("debt", k.code["2303"]))
	must(rcpt("equity", k.code["3101"]))
	eq(k.bal(k.code["1301"]), 400_00, "persediaan dari pemilik")
	eq(k.bal(k.code["3101"]), -200_00, "modal disetor")
	eq(k.bal(payable), -140_00-200_00, "hutang kepada pemilik")
	recon(k)
}
