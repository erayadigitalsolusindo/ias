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

// W25: rekap SPT Masa PPN (A1/A2, B1/B3), PPh, dan rekonsiliasi buku besar.
func TestW25SPT(t *testing.T) {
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
	mk := func(name string, npwp *string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w25"+name+sfx, "w25"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W25 " + name, NPWP: npwp, IsPKP: true})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp), mk("b", &npwp)
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	must(svc.ApplyTemplate(ctx, b, "jasa"))
	accts, err := svc.Accounts(ctx, a)
	must(err)
	code := map[string]uuid.UUID{}
	for _, x := range accts {
		code[x.Code] = x.ID
	}
	ps, err := svc.Periods(ctx, a)
	must(err)
	day := func(d string) string { return ps[0].Start[:8] + d }
	ar, rev, taxOut, adv := code["1201"], code["4101"], code["2201"], code["2302"]
	must(svc.SaveSalesSettings(ctx, a, SalesSettings{AR: &ar, Revenue: &rev, Tax: &taxOut, Advance: &adv, TermDays: 30}))
	ap, exp, taxIn, advIn, kas, pph := code["2101"], code["5204"], code["1503"], code["1502"], code["1101"], code["2202"]
	must(svc.SavePurchaseSettings(ctx, a, PurchaseSettings{AP: &ap, Expense: &exp, Tax: &taxIn, Advance: &advIn, Cash: &kas, PPH: &pph, TermDays: 30}))
	period := day("05")[:7]

	buyerNPWP := "9876543210987654"
	cust, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "customer", Code: "C1", Name: "Pelanggan", NPWP: &buyerNPWP})
	must(err)
	sellerNPWP := "555444333222111"
	sup, err := svc.CreatePartner(ctx, a, PartnerInput{Kind: "supplier", Code: "S1", Name: "Pemasok", NPWP: &sellerNPWP})
	must(err)

	// --- keluaran: dua faktur normal, satu pengganti, satu nota retur
	inv1, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 1000_00}}})
	must(err)
	inv2, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 500_00}}})
	must(err)
	inv3, err := svc.CreateInvoice(ctx, a, InvoiceInput{CustomerID: cust, Date: day("06"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 200_00}}})
	must(err)
	yy := day("05")[2:4]
	serials := []string{"01" + "00" + yy + "00000000301", "01" + "00" + yy + "00000000302", "01" + "00" + yy + "00000000303", "01" + "01" + yy + "00000000304"}
	_, err = svc.AddTaxSerials(ctx, a, TaxSerialsInput{Year: atoiYear(day("05")), Numbers: serials})
	must(err)
	list, err := svc.TaxSerials(ctx, a, 0, "", &Page{})
	must(err)
	serID := map[string]uuid.UUID{}
	for _, s := range list {
		serID[s.Number] = s.ID
	}
	id1, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv1, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, id1, serID[serials[0]]))
	id2, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv2, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, id2, serID[serials[1]]))
	rid, err := svc.ReplaceTaxOut(ctx, a, id2, day("06"))
	must(err)
	must(svc.IssueTaxOut(ctx, a, rid, serID[serials[3]]))
	id3, err := svc.CreateTaxOut(ctx, a, TaxOutInput{SalesInvoiceID: inv3, BuyerName: "Pelanggan", BuyerNPWP: &buyerNPWP})
	must(err)
	must(svc.IssueTaxOut(ctx, a, id3, serID[serials[2]]))
	cn, err := svc.CreateCreditNote(ctx, a, InvoiceInput{CustomerID: cust, Date: day("07"), WithTax: true, RefInvoiceID: &inv1, Lines: []SalesLineIn{{Description: "Retur", Qty: 1, Price: 100_00}}})
	must(err)
	_, err = svc.CreateTaxReturn(ctx, a, cn)
	must(err)

	// --- masukan: satu B1 (11,00) dan satu B3 (22,00)
	billP, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 100_00}}})
	must(err)
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: billP, NSFP: "01" + "00" + yy + "00000000501"})
	must(err)
	no := false
	billQ, err := svc.CreateBill(ctx, a, BillInput{SupplierID: sup, Date: day("05"), WithTax: true, Lines: []SalesLineIn{{Description: "Jasa", Qty: 1, Price: 200_00}}})
	must(err)
	_, err = svc.CreateTaxIn(ctx, a, TaxInInput{BillID: billQ, NSFP: "01" + "00" + yy + "00000000502", Creditable: &no, B3Reason: "no_relation"})
	must(err)

	// --- PPh: pembayaran memotong 2,00 lalu setoran menutup slip itu
	pay, err := svc.CreatePayment(ctx, a, PaymentInput{Kind: "payment", Date: day("08"), SupplierID: &sup, CashAccountID: kas, Amount: 111_00,
		PPHCode: "PPH23_JASA", PPHBase: 100_00, Allocations: []AllocInput{{InvoiceID: billP, Amount: 111_00}}})
	must(err)
	_, err = svc.CreateWithholdingSlip(ctx, a, pay)
	must(err)

	// --- rekap
	out, err := svc.SPTReport(ctx, a, period)
	must(err)
	if out.OutNormal.Count != 2 || out.OutNormal.PPN != 132_00 {
		t.Fatalf("A1: %+v", out.OutNormal)
	}
	if out.OutReplacement.Count != 1 || out.OutReplacement.PPN != 55_00 {
		t.Fatalf("A2: %+v", out.OutReplacement)
	}
	if out.InNormal.Count != 1 || out.InNormal.PPN != 11_00 || out.InB3.Count != 1 || out.InB3.PPN != 22_00 || out.InReplacement.Count != 0 {
		t.Fatalf("B1/B2/B3: %+v %+v %+v", out.InNormal, out.InReplacement, out.InB3)
	}
	if out.OutReturns.Count != 1 || out.OutReturns.DPP != -100_00 || out.OutReturns.PPN != -11_00 || out.OutReturns.Lines[0].Partner != "Pelanggan" {
		t.Fatalf("nota retur: %+v", out.OutReturns)
	}
	// 132 + 55 − retur 11 = 176
	if out.OutputPPN != 176_00 || out.InputPPN != 11_00 || out.Payable != 165_00 {
		t.Fatalf("PPN: %+v", out)
	}
	if out.Withheld != 2_00 || out.Deposited != 0 || out.DepositDiff != -2_00 {
		t.Fatalf("PPh: %+v", out)
	}
	gl := map[string]SPTGL{}
	for _, g := range out.GL {
		gl[g.Key] = g
	}
	if len(gl) != 3 {
		t.Fatalf("akun GL: %+v", out.GL)
	}
	if g := gl["ppn_out"]; g.Book != 176_00 || g.Tax != 176_00 || g.Diff != 0 {
		t.Fatalf("GL PPN keluaran: %+v", g)
	}
	// B3 tidak dikreditkan: buku besar 33,00, rekap kredit 11,00.
	if g := gl["ppn_in"]; g.Book != 33_00 || g.Tax != 11_00 || g.Diff != 22_00 {
		t.Fatalf("GL PPN masukan: %+v", g)
	}
	if g := gl["pph"]; g.Book != 2_00 || g.Tax != 2_00 || g.Diff != 0 {
		t.Fatalf("GL PPh: %+v", g)
	}

	// --- setoran menutup slip; ringkasan W24 ikut terisi
	deps, err := svc.TaxDeposits(ctx, a, period, &Page{})
	must(err)
	if len(deps) != 0 {
		t.Fatalf("setoran awal: %+v", deps)
	}
	slips, err := svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	depID, err := svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph23", Period: period, Amount: 2_00, BillingCode: "123456789012345", NTPN: "abc1234567890123", PaidDate: day("10"), SlipIDs: []uuid.UUID{slips[0].ID}})
	must(err)
	deps, err = svc.TaxDeposits(ctx, a, period, &Page{})
	must(err)
	if len(deps) != 1 || deps[0].Slips != 1 || deps[0].Covered != 2_00 {
		t.Fatalf("setoran tertaut: %+v", deps)
	}
	slips, err = svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	if slips[0].DepositID == nil || *slips[0].DepositID != depID {
		t.Fatalf("slip tanpa setoran: %+v", slips[0])
	}
	sum, err := svc.WithholdingSummary(ctx, a, period)
	must(err)
	if sum.Covered != 2_00 || sum.Diff != 0 {
		t.Fatalf("ringkasan: %+v", sum)
	}
	if out, err = svc.SPTReport(ctx, a, period); err != nil || out.Deposited != 2_00 || out.DepositDiff != 0 {
		t.Fatalf("rekap setelah setoran: %+v %v", out, err)
	}
	// --- setoran/kompensasi tidak mengubah pajak yang timbul; koreksi tetap dihitung
	books := func(step string, wantOut, wantIn, wantPPH Money) {
		t.Helper()
		out, err := svc.SPTReport(ctx, a, period)
		must(err)
		got := map[string]Money{}
		for _, g := range out.GL {
			got[g.Key] = g.Book
		}
		rec, err := svc.TaxRecap(ctx, a, day("01"), day("28"))
		must(err)
		if got["ppn_out"] != wantOut || got["ppn_in"] != wantIn || got["pph"] != wantPPH {
			t.Fatalf("SPT %s: %v", step, got)
		}
		if rec.Output.GL != wantOut || rec.Input.GL != wantIn || rec.PPh.GL != wantPPH {
			t.Fatalf("rekap pajak %s: %v %v %v", step, rec.Output.GL, rec.Input.GL, rec.PPh.GL)
		}
	}
	dr := func(id uuid.UUID, m Money) Line { return Line{AccountID: id, Debit: m} }
	cr := func(id uuid.UUID, m Money) Line { return Line{AccountID: id, Credit: m} }
	post := func(lines ...Line) uuid.UUID {
		t.Helper()
		id, err := svc.CreateJournal(ctx, a, JournalInput{Date: day("10"), Memo: "uji", Lines: lines})
		must(err)
		_, err = svc.PostJournal(ctx, a, id)
		must(err)
		return id
	}
	books("awal", 176_00, 33_00, 2_00)
	for _, x := range []struct {
		step  string
		lines []Line
	}{
		{"PPh lewat kas", []Line{dr(pph, 2_00), cr(kas, 2_00)}},
		{"PPh tanpa kas", []Line{dr(pph, 2_00), cr(adv, 2_00)}},
		{"PPh dengan biaya bank", []Line{dr(pph, 2_00), dr(exp, 1_00), cr(kas, 3_00)}},
		{"PPN lewat kas", []Line{dr(taxOut, 50_00), cr(kas, 50_00)}},
		{"PPN tanpa kas dengan denda", []Line{dr(taxOut, 50_00), dr(exp, 1_00), cr(adv, 51_00)}},
		{"kompensasi PPN", []Line{dr(taxOut, 40_00), cr(taxIn, 33_00), cr(kas, 7_00)}},
		{"PPN dengan pembulatan", []Line{dr(taxOut, 50_50), cr(kas, 50_00), cr(rev, 50)}},
	} {
		id := post(x.lines...)
		books(x.step, 176_00, 33_00, 2_00)
		rid, err := svc.ReverseJournal(ctx, a, id, day("11"))
		must(err)
		_, err = svc.PostJournal(ctx, a, rid)
		must(err)
		books(x.step+" dibalik", 176_00, 33_00, 2_00)
	}
	post(dr(exp, 5_00), cr(pph, 5_00))
	books("PPh manual", 176_00, 33_00, 7_00)
	post(dr(pph, 1_00), cr(exp, 1_00))
	books("koreksi PPh ke beban", 176_00, 33_00, 6_00)
	post(dr(pph, 1_00), cr(ap, 1_00))
	books("koreksi PPh ke utang usaha", 176_00, 33_00, 5_00)
	post(dr(rev, 10_00), dr(taxOut, 1_10), cr(kas, 11_10))
	books("retur tunai", 174_90, 33_00, 5_00)
	post(dr(exp, 3_00), cr(taxIn, 3_00))
	books("PPN masukan dibebankan", 174_90, 30_00, 5_00)

	// --- batas: tautan ganda, jumlah melebihi setoran, lepas tautan
	if err := svc.AssignSlips(ctx, a, depID, []uuid.UUID{slips[0].ID}); !errors.Is(err, ErrSlipLink) {
		t.Fatalf("tautkan slip yang sudah tertaut: %v", err)
	}
	dep2, err := svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph23", Period: period, Amount: 1_00, BillingCode: "123456789012346", NTPN: "ABC1234567890124", PaidDate: day("11")})
	must(err)
	if err := svc.AssignSlips(ctx, a, dep2, []uuid.UUID{slips[0].ID}); !errors.Is(err, ErrSlipLink) {
		t.Fatalf("tautkan melebihi setoran: %v", err)
	}
	if err := svc.UnassignSlip(ctx, a, depID, slips[0].ID); err != nil {
		t.Fatal(err)
	}
	slips, err = svc.WithholdingSlips(ctx, a, period, &Page{})
	must(err)
	if slips[0].DepositID != nil {
		t.Fatalf("tautan tidak lepas: %+v", slips[0])
	}
	if err := svc.UnassignSlip(ctx, a, dep2, slips[0].ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("lepas dari setoran lain: %v", err)
	}

	// --- jenis setoran harus cocok dengan kode PPh slip
	depPPN, err := svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "ppn", Period: period, Amount: 2_00, BillingCode: "123456789012347", NTPN: "ABC1234567890125", PaidDate: day("11")})
	must(err)
	if err := svc.AssignSlips(ctx, a, depPPN, []uuid.UUID{slips[0].ID}); !errors.Is(err, ErrSlipLink) {
		t.Fatalf("setoran PPN menutup slip PPh: %v", err)
	}
	dep42, err := svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "pph4_2", Period: period, Amount: 2_00, BillingCode: "123456789012348", NTPN: "ABC1234567890126", PaidDate: day("11")})
	must(err)
	if err := svc.AssignSlips(ctx, a, dep42, []uuid.UUID{slips[0].ID}); !errors.Is(err, ErrSlipLink) {
		t.Fatalf("setoran PPh 4(2) menutup slip PPh 23: %v", err)
	}
	depOther, err := svc.CreateTaxDeposit(ctx, a, DepositInput{TaxKind: "other", Period: period, Amount: 2_00, BillingCode: "123456789012349", NTPN: "ABC1234567890127", PaidDate: day("11")})
	must(err)
	if err := svc.AssignSlips(ctx, a, depOther, []uuid.UUID{slips[0].ID}); err != nil {
		t.Fatalf("setoran lain menutup slip: %v", err)
	}
	if err := svc.UnassignSlip(ctx, a, depOther, slips[0].ID); err != nil {
		t.Fatal(err)
	}

	// --- RLS + izin + validasi masa
	if r, err := svc.SPTReport(ctx, b, period); err != nil || r.OutNormal.Count != 0 || r.InNormal.Count != 0 || len(r.GL) != 0 {
		t.Fatalf("b melihat rekap a: %+v %v", r, err)
	}
	if _, err := svc.SPTReport(ctx, a, "2026-13"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("masa tidak sah: %v", err)
	}
	vk, err := as.LoginEraya(ctx, "http://test", "w25view"+sfx, "w25view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	if _, err := svc.SPTReport(ctx, viewer, period); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("viewer tanpa anggota: %v", err)
	}
}
