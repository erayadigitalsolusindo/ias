package ledger

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// Laporan operasional: gaji, honorarium/PPh 26, laba per barang, bukti potong, biaya; RLS dan validasi.
func TestReportsOps(t *testing.T) {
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
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "rops"+name+sfx, "rops"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		npwp := "1234567890123456"
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT ROPS " + name, NPWP: &npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	must(svc.ApplyTemplate(ctx, a, "dagang"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	code := map[string]uuid.UUID{}
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	period := ps[0].Start[:7]
	year := atoiYear(ps[0].Start)
	day := func(d string) string { return period + "-" + d }

	ar, rev, ap, kas, inv, cogs := code["1201"], code["4102"], code["2101"], code["1101"], code["1301"], code["5101"]
	opex, rent, pph := code["5201"], code["5202"], code["2202"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, TermDays: 30}))
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &rent, Cash: &kas, PPH: &pph, TermDays: 30}))
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok"})
	must(err)
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan"})
	must(err)

	// --- laba per barang: beli 10 @1.000, jual 5 @2.000, retur 1; jasa dan baris tanpa barang tidak punya HPP
	wh, err := svc.SaveWarehouse(ctx, a, nil, WarehouseInput{Code: "G1", Name: "Gudang"})
	must(err)
	x, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "X", Name: "Barang X", Kind: "goods", TrackStock: true, InvAcct: &inv, CogsAcct: &cogs})
	must(err)
	jasa, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "J", Name: "Jasa", Kind: "service"})
	must(err)
	_, err = svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("02"), WarehouseID: &wh, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: 10, Price: 1000_00}}})
	must(err)
	i1, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WarehouseID: &wh, Lines: []SalesLineIn{
		{ItemID: &x, Description: "X", Qty: 5, Price: 2000_00}, {ItemID: &jasa, Description: "Jasa", Qty: 1, Price: 500_00}, {Description: "Lain", Qty: 1, Price: 100_00}}})
	must(err)
	_, err = svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("06"), WarehouseID: &wh, RefInvoiceID: &i1, Lines: []SalesLineIn{{ItemID: &x, Description: "X", Qty: 1, Price: 2000_00}}})
	must(err)
	it, err := svc.ItemSales(ctx, a, day("01"), day("28"))
	must(err)
	if len(it.Rows) != 3 || it.Revenue != 8_600_00 || it.CostedRevenue != 8_000_00 || it.Cost != 4_000_00 || it.Margin != 4_000_00 {
		t.Fatalf("laba per barang: %+v", it)
	}
	if r := it.Rows[0]; r.Code != "X" || r.Qty != 4 || r.Docs != 2 || !r.Costed || r.Margin != 4_000_00 {
		t.Fatalf("barang X: %+v", r)
	}
	if it.Rows[1].Costed || it.Rows[1].Code != "J" || it.Rows[2].ItemID != nil || it.Rows[2].Revenue != 100_00 {
		t.Fatalf("baris tanpa HPP: %+v", it.Rows[1:])
	}

	// --- biaya: tagihan dan biaya tunai punya pemasok, jurnal umum tidak; pembalik mengikuti pemasok asal; HPP tidak ikut
	billID, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("07"), Lines: []SalesLineIn{{Description: "Sewa", Qty: 1, Price: 1000_00}}})
	must(err)
	_, err = svc.CreateExpense(ctx, a, ExpenseInput{Date: day("08"), SupplierID: &sup, ExpenseAccountID: rent, CashAccountID: kas, Amount: 200_00})
	must(err)
	post := func(lines ...Line) uuid.UUID {
		t.Helper()
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: day("09"), Memo: "uji", Lines: lines})
		must(err)
		_, err = svc.PostJournal(ctx, a, id)
		must(err)
		return id
	}
	post(Line{AccountID: opex, Debit: 300_00}, Line{AccountID: kas, Credit: 300_00})
	ex, err := svc.ExpenseReport(ctx, a, year)
	must(err)
	month := int(atoiMonth(period)) - 1
	if ex.Total != 1_500_00 || ex.Months[month] != 1_500_00 || len(ex.Rows) != 2 || ex.Rows[0].Code != "5201" || ex.Rows[1].Total != 1_200_00 || ex.Rows[1].Section != "opex" {
		t.Fatalf("biaya: %+v", ex)
	}
	if len(ex.Suppliers) != 2 || ex.Suppliers[0].Name != "Pemasok" || ex.Suppliers[0].Docs != 2 || ex.Suppliers[0].Total != 1_200_00 || ex.Suppliers[1].SupplierID != nil || ex.Suppliers[1].Total != 300_00 {
		t.Fatalf("biaya per pemasok: %+v", ex.Suppliers)
	}

	// --- bukti potong: satu tanpa slip, lalu tanpa setoran, lalu disetor
	_, err = svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("10"), SupplierID: &sup, CashAccountID: kas, Amount: 1000_00,
		PPHCode: "PPH23_JASA", PPHBase: 1000_00, Allocations: []AllocInput{{InvoiceID: billID, Amount: 1000_00}}})
	must(err)
	wr, err := svc.WithholdingReport(ctx, a, year)
	must(err)
	if wr.MissingCount != 1 || wr.MissingAmount != 20_00 || len(wr.Slips) != 0 {
		t.Fatalf("belum ada bukti potong: %+v", wr)
	}
	_, err = svc.GenerateWithholdingSlips(ctx, a, period)
	must(err)
	wr, err = svc.WithholdingReport(ctx, a, year)
	must(err)
	if wr.MissingCount != 0 || wr.Total.Withheld != 20_00 || wr.Total.Outstanding != 20_00 || len(wr.Months) != 1 || wr.Months[0].Key != period || len(wr.Codes) != 1 || wr.Codes[0].Key != "PPH23_JASA" {
		t.Fatalf("belum disetor: %+v", wr)
	}
	slips, err := svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	_, err = svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph23", Period: period, Amount: 20_00, BillingCode: "123456789012345", NTPN: "ABC1234567890123", PaidDate: day("20"), SlipIDs: []uuid.UUID{slips[0].ID}})
	must(err)
	wr, err = svc.WithholdingReport(ctx, a, year)
	must(err)
	if wr.Total.Deposited != 20_00 || wr.Total.Outstanding != 0 || wr.Slips[0].NTPN != "ABC1234567890123" || wr.Slips[0].PaidDate != day("20") {
		t.Fatalf("sudah disetor: %+v", wr)
	}

	// --- gaji: dua masa, satu karyawan DTP; honorarium dan PPh 26 hanya tahun yang diminta
	_, err = svc.ImportTER(ctx, a, []TERInput{{Category: "A", Min: 0, Rate: "1"}, {Category: "C", Min: 0, Rate: "2"}})
	must(err)
	e1, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E1", Name: "Budi", PTKPStatus: "TK/0", Active: true})
	must(err)
	e2, err := svc.SaveEmployee(ctx, a, uuid.Nil, EmployeeInput{Code: "E2", Name: "Sari", PTKPStatus: "K/3", DTP: true, Active: true})
	must(err)
	y := ps[0].Start[:4]
	_, err = svc.SavePayrollRun(ctx, a, y+"-01", []PayrollLineInput{{EmployeeID: e1, Gross: 5_000_000_00}})
	must(err)
	_, err = svc.SavePayrollRun(ctx, a, y+"-02", []PayrollLineInput{{EmployeeID: e1, Gross: 5_000_000_00}, {EmployeeID: e2, Gross: 10_000_000_00}})
	must(err)
	pr, err := svc.PayrollReport(ctx, a, year)
	must(err)
	if len(pr.Employees) != 2 || len(pr.Months) != 2 || pr.Gross != 20_000_000_00 || pr.PPH21 != 100_000_00 || pr.DTP != 200_000_00 || pr.Net != 19_900_000_00 {
		t.Fatalf("rekap gaji: %+v", pr)
	}
	if e := pr.Employees[0]; e.Code != "E1" || e.Months != 2 || e.Gross != 10_000_000_00 || e.PPH21 != 100_000_00 || pr.Months[1].Employees != 2 || pr.Months[0].JournalStatus != "" {
		t.Fatalf("baris gaji: %+v", pr)
	}
	for _, d := range []string{y + "-03-10", "2020-03-10"} {
		_, err = svc.SaveHonorarium(ctx, a, HonorariumInput{Date: d, Kind: "bukan_pegawai", Recipient: "Ani", Gross: 10_000_000_00})
		must(err)
		_, err = svc.SavePPH26(ctx, a, PPh26Input{Date: d, Recipient: "John", Country: "SG", Gross: 1_000_000_00})
		must(err)
	}
	hr, err := svc.HonorariumReport(ctx, a, year)
	must(err)
	if len(hr.Honoraria) != 1 || len(hr.Foreign) != 1 || hr.HonorGross != 10_000_000_00 || hr.HonorPPH21 != 250_000_00 || hr.ForeignPPH26 != 200_000_00 {
		t.Fatalf("honorarium: %+v", hr)
	}
	if all, err := svc.Honoraria(ctx, a); err != nil || len(all) != 2 {
		t.Fatalf("daftar honorarium semua tahun: %d %v", len(all), err)
	}

	// --- perusahaan lain kosong; tahun tidak sah dan bukan anggota ditolak
	if v, err := svc.PayrollReport(ctx, b, year); err != nil || len(v.Employees) != 0 {
		t.Fatalf("b melihat gaji a: %+v %v", v, err)
	}
	if v, err := svc.ItemSales(ctx, b, day("01"), day("28")); err != nil || len(v.Rows) != 0 {
		t.Fatalf("b melihat penjualan a: %+v %v", v, err)
	}
	if v, err := svc.ExpenseReport(ctx, b, year); err != nil || v.Total != 0 || len(v.Suppliers) != 0 {
		t.Fatalf("b melihat biaya a: %+v %v", v, err)
	}
	if v, err := svc.WithholdingReport(ctx, b, year); err != nil || len(v.Slips) != 0 {
		t.Fatalf("b melihat bukti potong a: %+v %v", v, err)
	}
	if _, err := svc.PayrollReport(ctx, a, 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("tahun tidak sah: %v", err)
	}
	outsider := b
	outsider.Company = a.Company
	if _, err := svc.PayrollReport(ctx, outsider, year); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("bukan anggota: %v", err)
	}
}
