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

// Pembelian & hutang: PO, tagihan ber-PPN masukan (kreditabel/tidak), nota debit, pembayaran + alokasi, uang muka,
// biaya langsung, laporan, RLS, izin. Tidak menegaskan status verifikasi tax_codes.
func TestW15Purchase(t *testing.T) {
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
	mk := func(name string, npwp *string, pkp bool) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w15"+name+sfx, "w15"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W15 " + name, NPWP: npwp, IsPKP: pkp})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp, true), mk("b", nil, false)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	code := map[string]uuid.UUID{}
	accts, err := svc.Accounts(ctx, a)
	must(err)
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(d string) string { return ps[0].Start[:8] + d }
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok Satu"})
	must(err)
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
	must(err)
	supB, err := svc.CreatePartner(ctx, b, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok B"})
	must(err)
	bal := func(acc uuid.UUID) (v Money) { // debit − kredit akun, jurnal posted
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT COALESCE(sum(((l.debit-l.credit)*100)::bigint),0) FROM journal_lines l JOIN journals j ON j.id=l.journal_id WHERE l.account_id=$1 AND j.status='posted'`, acc).Scan(&v)
		}))
		return
	}

	// --- pengaturan
	ap, exp, ppn, adv, kas := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"]
	in := BillInput{SupplierID: sup, SupplierRef: "INV-S1/001", Date: day("05"), WithTax: true, Lines: []SalesLineIn{
		{Description: "Barang A", Qty: 2, Price: 100_00, DiscountPct: 10}, {Description: "Barang B", Qty: 1, Price: 50_50}}}
	_, err = svc.CreateBill(ctx, a, in)
	is(err, ErrPurchaseSettings, "tanpa pengaturan")
	is(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &exp, Expense: &exp}), ErrAccountInvalid, "hutang bukan kewajiban")
	is(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Cash: &ppn}), ErrAccountInvalid, "kas bukan akun kas/bank")
	is(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, TermDays: 999}), ErrInvalid, "termin")
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &ppn, Advance: &adv, Cash: &kas, TermDays: 30}))

	// --- tagihan kreditabel: net 230,50, PPN 25,36, total 255,86
	id1, err := svc.CreateBill(ctx, a, in)
	must(err)
	b1, err := svc.Bill(ctx, a, id1)
	must(err)
	eq(b1.Net, 230_50, "net")
	eq(b1.Tax, 25_36, "ppn")
	eq(b1.Total, 255_86, "total")
	eq(b1.Outstanding, 255_86, "sisa")
	if !b1.TaxCreditable || b1.TaxSnapshot == nil || b1.TaxSnapshot.Code != "PPN_STD" || b1.SupplierRef != "INV-S1/001" {
		t.Fatalf("salinan pajak: %+v", b1)
	}
	eq(bal(ppn), 25_36, "PPN masukan (debit)")
	eq(bal(exp), 230_50, "beban")
	eq(bal(ap), -255_86, "hutang (kredit)")

	// --- tagihan PPN tak kreditabel: PPN 11,00 masuk beban, PPN masukan tidak bertambah
	in2 := BillInput{SupplierID: sup, Date: day("06"), WithTax: true, NonCreditable: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}}
	id2, err := svc.CreateBill(ctx, a, in2)
	must(err)
	b2, _ := svc.Bill(ctx, a, id2)
	eq(b2.Tax, 11_00, "ppn tak kreditabel")
	if b2.TaxCreditable {
		t.Fatal("harus tak kreditabel")
	}
	eq(bal(ppn), 25_36, "PPN masukan tak berubah")
	eq(bal(exp), 230_50+111_00, "beban memuat PPN")

	// --- nota debit atas tagihan 1: 10,00 + PPN 1,10 (mewarisi kreditabel); melebihi sisa ditolak
	dn := BillInput{SupplierID: sup, Date: day("10"), WithTax: true, RefBillID: &id1, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 10_00}}}
	dnID, err := svc.CreateDebitNote(ctx, a, dn)
	must(err)
	d1, _ := svc.Bill(ctx, a, dnID)
	eq(d1.Total, 11_10, "nota debit total")
	b1, _ = svc.Bill(ctx, a, id1)
	eq(b1.Outstanding, 255_86-11_10, "sisa setelah nota debit")
	eq(bal(ppn), 25_36-1_10, "PPN masukan berkurang")
	big := dn
	big.Lines = []SalesLineIn{{Description: "x", Qty: 1, Price: 999_00}}
	_, err = svc.CreateDebitNote(ctx, a, big)
	is(err, ErrOverAllocated, "nota debit melebihi sisa")
	_, err = svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("10"), RefBillID: &id1, Lines: dn.Lines}) // CreateBill mengabaikan ref
	must(err)

	// --- pembayaran 300: alokasi 244,76 ke tagihan 1, sisa 55,24 = uang muka
	pay := PaymentInput{Kind: "payment", Date: day("15"), SupplierID: &sup, CashAccountID: kas, Amount: 300_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 244_76}}}
	over := pay
	over.Allocations = []AllocInput{{InvoiceID: id1, Amount: 300_00}}
	_, err = svc.CreatePayment(ctx, a, over)
	is(err, ErrOverAllocated, "alokasi melebihi sisa tagihan")
	payID, err := svc.CreatePayment(ctx, a, pay)
	must(err)
	b1, _ = svc.Bill(ctx, a, id1)
	eq(b1.Outstanding, 0, "tagihan 1 lunas")
	eq(bal(adv), 55_24, "uang muka dibayar")
	eq(bal(kas), -300_00, "kas keluar")
	pl, err := svc.Payments(ctx, a, &Page{})
	must(err)
	eq(pl[0].Unapplied, 55_24, "uang muka belum dialokasikan")

	// --- alokasi uang muka ke tagihan 2: 50,00; melebihi sisa uang muka ditolak
	is(svc.ApplyPurchaseAdvance(ctx, a, payID, id2, 60_00, day("20")), ErrOverAllocated, "melebihi uang muka")
	must(svc.ApplyPurchaseAdvance(ctx, a, payID, id2, 50_00, day("20")))
	b2, _ = svc.Bill(ctx, a, id2)
	eq(b2.Outstanding, 61_00, "sisa tagihan 2")
	eq(bal(adv), 5_24, "uang muka tersisa")

	// --- pembayaran tanpa tagihan dan biaya langsung
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "no_bill", Date: day("21"), CashAccountID: kas, CounterAccountID: &kas, Amount: 1_00})
	is(err, ErrAccountInvalid, "akun lawan kas")
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "no_bill", Date: day("21"), CashAccountID: kas, CounterAccountID: &exp, Amount: 20_00, SupplierID: &sup})
	must(err)
	_, err = svc.CreateExpense(ctx, a, ExpenseInput{Date: day("22"), ExpenseAccountID: ap, CashAccountID: kas, Amount: 5_00})
	is(err, ErrAccountInvalid, "akun biaya bukan beban")
	_, err = svc.CreateExpense(ctx, a, ExpenseInput{Date: day("22"), ExpenseAccountID: exp, CashAccountID: kas, Amount: 15_00, SupplierID: &cust})
	is(err, ErrInvalid, "pemasok berupa pelanggan")
	_, err = svc.CreateExpense(ctx, a, ExpenseInput{Date: day("22"), ExpenseAccountID: exp, CashAccountID: kas, Amount: 15_00})
	must(err)
	el, err := svc.Expenses(ctx, a, &Page{})
	must(err)
	if len(el) != 1 || el[0].Amount != 15_00 {
		t.Fatalf("biaya: %+v", el)
	}

	// --- PO: status, jadikan tagihan, terkunci setelahnya
	po := OrderInput{SupplierID: sup, Date: day("02"), ExpectedDate: day("12"), Lines: []SalesLineIn{{Description: "Pesanan", Qty: 3, Price: 10_00}}}
	_, err = svc.SaveOrder(ctx, a, nil, OrderInput{SupplierID: cust, Date: day("02"), Lines: po.Lines})
	is(err, ErrInvalid, "PO ke pelanggan")
	poID, err := svc.SaveOrder(ctx, a, nil, po)
	must(err)
	must(svc.SetOrderStatus(ctx, a, poID, "sent"))
	must(svc.SetOrderStatus(ctx, a, poID, "partial"))
	is(svc.SetOrderStatus(ctx, a, poID, "bogus"), ErrInvalid, "status tak dikenal")
	po.Memo = "ubah"
	_, err = svc.SaveOrder(ctx, a, &poID, po)
	must(err)
	billID, err := svc.OrderToBill(ctx, a, poID, day("25"), "S1/77", false, nil)
	must(err)
	ob, _ := svc.Bill(ctx, a, billID)
	eq(ob.Total, 30_00, "tagihan dari PO")
	o, _ := svc.Order(ctx, a, poID)
	if o.Status != "completed" || o.BillID == nil || *o.BillID != billID || o.Memo != "ubah" {
		t.Fatalf("PO: %+v", o)
	}
	_, err = svc.OrderToBill(ctx, a, poID, day("25"), "", false, nil)
	is(err, ErrOrderLocked, "PO sudah ditagih")
	_, err = svc.SaveOrder(ctx, a, &poID, po)
	is(err, ErrOrderLocked, "ubah PO selesai")

	// --- laporan (semua tagihan masih jatuh tempo 30 hari dari Januari)
	ag, err := svc.PayablesAging(ctx, a, ps[0].Start[:5]+"12-31")
	must(err)
	// sisa: tagihan 2 = 61,00; tagihan tanpa PPN dari CreateBill (10,00); tagihan PO 30,00
	eq(ag.Totals.Total, 61_00+10_00+30_00, "umur hutang total")
	eq(ag.Totals.Over90, ag.Totals.Total, "umur hutang >90")
	card, err := svc.PayablesCard(ctx, a, sup, day("01"), ps[0].Start[:5]+"12-31")
	must(err)
	eq(card.Closing, 61_00+10_00+30_00, "saldo kartu hutang (uang muka belum dialokasikan tidak terhitung)")
	pr, err := svc.PurchaseReport(ctx, a, day("01"), ps[0].Start[:5]+"12-31")
	must(err)
	eq(pr.Net, 230_50+100_00-10_00+10_00+30_00, "laporan pembelian net")
	if len(pr.ByCust) != 1 || pr.ByCust[0].Total != pr.Total {
		t.Fatalf("per pemasok: %+v", pr.ByCust)
	}

	// --- RLS: perusahaan b tidak melihat data a dan tidak bisa mengalokasikan ke tagihan a
	if l, _ := svc.Bills(ctx, b, "", nil, "", &Page{}); len(l) != 0 {
		t.Fatal("b melihat tagihan a")
	}
	_, err = svc.Bill(ctx, b, id1)
	is(err, ErrNotFound, "tagihan perusahaan lain")
	_, err = svc.OrderToBill(ctx, b, poID, day("25"), "", false, nil)
	is(err, ErrNotFound, "PO perusahaan lain")
	_, err = svc.CreatePayment(ctx, b, PaymentInput{Kind: "payment", Date: day("20"), SupplierID: &supB, CashAccountID: kas, Amount: 10_00,
		Allocations: []AllocInput{{InvoiceID: id1, Amount: 10_00}}})
	if err == nil {
		t.Fatal("alokasi ke tagihan perusahaan lain lolos")
	}

	// --- izin: pembaca membaca, tidak menulis
	vk, err := as.LoginEraya(ctx, "http://test", "w15view"+sfx, "w15view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	_, err = svc.Bills(ctx, viewer, "", nil, "", &Page{})
	must(err)
	_, err = svc.CreateBill(ctx, viewer, in)
	is(err, company.ErrForbidden, "viewer membuat tagihan")
	is(svc.SavePurchaseSettings(ctx, viewer, PurchaseSettings{AP: &ap, Expense: &exp}), company.ErrForbidden, "viewer mengubah pengaturan")

	// --- pajak: tanpa NPWP tidak bisa PPN masukan
	accB, _ := svc.Accounts(ctx, b)
	cb := map[string]uuid.UUID{}
	for _, x := range accB {
		cb[x.Code] = x.ID
	}
	apB, expB := cb["2101"], cb["5204"]
	must(svc.SavePurchaseSettings(ctx, b, PurchaseSettings{AP: &apB, Expense: &expB, TermDays: 30}))
	_, err = svc.CreateBill(ctx, b, BillInput{SupplierID: supB, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "x", Qty: 1, Price: 1_00}}})
	is(err, ErrTaxDisabled, "ppn tanpa NPWP")
}
