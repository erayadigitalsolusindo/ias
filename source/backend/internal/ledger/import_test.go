package ledger

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
)

// ---- Unit: parser dan aturan murni (tanpa DB) ----

func TestImportParsers(t *testing.T) {
	money := []struct {
		in   string
		want Money
		bad  bool
	}{
		{"", 0, false},
		{"1.500.000,50", 150000050, false},
		{"1500000.5", 150000050, false},
		{"  Rp 12.000 ", 1200000, false},
		{"0,05", 5, false},
		{"1.500", 150000, false}, // titik = pemisah ribuan
		{"-5", 0, true},
		{"1,234", 0, true}, // 3 angka desimal
		{"abc", 0, true},
	}
	for _, c := range money {
		got, err := parseImportMoney(c.in)
		if c.bad {
			if err == nil {
				t.Fatalf("parseImportMoney(%q) harus galat, dapat %v", c.in, got)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("parseImportMoney(%q) = %v, %v; mau %v", c.in, got, err, c.want)
		}
	}
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"1", true}, {"ya", true}, {"", false}, {"0", false}, {"tidak", false}, {"mungkin", false},
	} {
		got, err := parseImportBool(c.in)
		if c.in == "mungkin" {
			if err == nil {
				t.Fatal("nilai boolean tak dikenal harus galat")
			}
			continue
		}
		if err != nil || got != c.want {
			t.Fatalf("parseImportBool(%q) = %v, %v", c.in, got, err)
		}
	}

	headers, rows, err := parseImportCSV("\ufeffcode;name\r\n1101;Kas\r\n\r\n1102;Bank\r\n")
	if err != nil || len(headers) != 2 || headers[1] != "name" || len(rows) != 2 || rows[1][1] != "Bank" {
		t.Fatalf("CSV titik koma: %v %v %v", headers, rows, err)
	}
	headers, rows, err = parseImportCSV("code,name\n1101,Kas\n")
	if err != nil || headers[0] != "code" || len(rows) != 1 {
		t.Fatalf("CSV koma: %v %v %v", headers, rows, err)
	}
	if _, _, err = parseImportCSV("   \n"); !errors.Is(err, ErrImportEmpty) {
		t.Fatalf("CSV kosong: %v", err)
	}
	big := strings.Repeat("a", maxImportBytes+1)
	if _, _, err = parseImportCSV(big); !errors.Is(err, ErrImportTooLarge) {
		t.Fatalf("CSV terlalu besar: %v", err)
	}
	many := "code;name\n" + strings.Repeat("1;x\n", maxImportRows+1)
	if _, _, err = parseImportCSV(many); !errors.Is(err, ErrImportTooManyRows) {
		t.Fatalf("baris terlalu banyak: %v", err)
	}
	if _, err := (&Service{}).ImportTemplate("coa"); err != nil {
		t.Fatal(err)
	} else if _, err := (&Service{}).ImportTemplate("lain"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("templat tak dikenal: %v", err)
	}
}

// ---- Integrasi: impor lewat role aplikasi (RLS), dua perusahaan, izin, transaksi utuh ----

func TestW9Imports(t *testing.T) {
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
		tk, err := as.LoginEraya(ctx, "http://test", "w9"+name+sfx, "w9"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W9 " + name})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	a, b := mk("a"), mk("b")
	must(svc.ApplyTemplate(ctx, a, "jasa"))
	before, err := svc.Accounts(ctx, a)
	must(err)

	// Templat COA apa adanya harus bisa langsung diimpor ke perusahaan baru.
	tpl, err := svc.ImportTemplate("coa")
	must(err)
	if n, issues, err := svc.CommitImport(ctx, mk("c"), ImportInput{Type: "coa", Content: string(tpl)}); err != nil || n != 9 {
		t.Fatalf("impor templat COA: %d %+v %v", n, issues, err)
	}

	// Kode bebas (tanda hubung, titik, huruf); besar-kecil huruf dibedakan, seperti tertulis di panduan impor.
	codeCSV := "code;name;class;parent_code;is_group;is_cash_bank\r\n1000-0000;Grup;asset;;1;0\r\n1000-0001;A;asset;1000-0000;0;0\r\nKAS-001;B;asset;;0;0\r\nkas-001;C;asset;;0;0\r\n10.01;D;asset;;0;0"
	if n, issues, err := svc.CommitImport(ctx, mk("d"), ImportInput{Type: "coa", Content: codeCSV}); err != nil || n != 5 {
		t.Fatalf("kode akun bebas: %d %+v %v", n, issues, err)
	}

	// --- COA: pratinjau valid, lalu konfirmasi menulis semuanya ---
	coaCSV := "code;name;class;parent_code;is_group;is_cash_bank\r\n" +
		"9100;Aset Lancar Uji;asset;;1;0\r\n" +
		"9101;Kas Uji;asset;9100;0;1\r\n" +
		"9200;Utang Uji;liability;;1;0"
	pv, err := svc.PreviewImport(ctx, a, ImportInput{Type: "coa", Content: coaCSV})
	must(err)
	if pv.Total != 3 || pv.Valid != 3 || pv.Invalid != 0 || len(pv.Headers) != 6 {
		t.Fatalf("pratinjau COA: %+v", pv)
	}
	n, issues, err := svc.CommitImport(ctx, a, ImportInput{Type: "coa", Content: coaCSV})
	must(err)
	if n != 3 || len(issues) != 0 {
		t.Fatalf("commit COA: %d %+v", n, issues)
	}
	after, err := svc.Accounts(ctx, a)
	must(err)
	if len(after) != len(before)+3 {
		t.Fatalf("akun bertambah %d, mau 3", len(after)-len(before))
	}

	// --- kolom noncurrent opsional: terbaca, dan ditolak di luar aset/kewajiban ---
	ncHead := "code;name;class;parent_code;is_group;is_cash_bank;noncurrent\r\n"
	n, issues, err = svc.CommitImport(ctx, a, ImportInput{Type: "coa", Content: ncHead + "9400;Investasi Uji;asset;;0;0;1\r\n9401;Piutang Uji;asset;;0;0;"})
	must(err)
	if n != 2 || len(issues) != 0 {
		t.Fatalf("commit noncurrent: %d %+v", n, issues)
	}
	if after, err = svc.Accounts(ctx, a); err != nil {
		t.Fatal(err)
	}
	for _, x := range after {
		if x.Code == "9400" && !x.Noncurrent || x.Code == "9401" && x.Noncurrent {
			t.Fatalf("penanda dari impor: %+v", x)
		}
	}
	if pv, err = svc.PreviewImport(ctx, a, ImportInput{Type: "coa", Content: ncHead + "9402;Modal Uji;equity;;0;0;1"}); err != nil || pv.Invalid != 1 {
		t.Fatalf("noncurrent di ekuitas: %+v %v", pv, err)
	}

	// --- COA: satu baris salah = tidak ada yang ditulis (bukan separuh) ---
	badCOA := "code;name;class;parent_code;is_group;is_cash_bank\r\n" +
		"9300;Grup Baru;asset;;1;0\r\n" +
		"9301;Anak Salah;asset;9999;0;0\r\n" +
		"9300;Ganda;asset;;1;0"
	pv, err = svc.PreviewImport(ctx, a, ImportInput{Type: "coa", Content: badCOA})
	must(err)
	if pv.Invalid != 2 || pv.Valid != 1 {
		t.Fatalf("pratinjau COA salah: %+v", pv)
	}
	n, issues, err = svc.CommitImport(ctx, a, ImportInput{Type: "coa", Content: badCOA})
	if !errors.Is(err, ErrImportInvalidRows) || n != 0 || len(issues) != 2 || issues[0].Line != 3 {
		t.Fatalf("commit COA salah: n=%d issues=%+v err=%v", n, issues, err)
	}
	again, err := svc.Accounts(ctx, a)
	must(err)
	if len(again) != len(after) {
		t.Fatalf("impor gagal menulis data separuh: %d -> %d", len(after), len(again))
	}

	// --- pelanggan: impor, duplikat ditolak, RLS antar perusahaan ---
	custCSV := "code;name;npwp;email;phone;address\r\n" +
		"C-001;Toko Sinar;123456789012345;sinar@example.com;0215550100;Jl. Merdeka 1"
	n, _, err = svc.CommitImport(ctx, a, ImportInput{Type: "customers", Content: custCSV})
	must(err)
	if n != 1 {
		t.Fatalf("commit pelanggan: %d", n)
	}
	pl, err := svc.Partners(ctx, a, "customer", MasterFilter{}, &Page{})
	must(err)
	if len(pl) != 1 || pl[0].Code != "C-001" || pl[0].Kind != "customer" {
		t.Fatalf("pelanggan: %+v", pl)
	}
	pv, err = svc.PreviewImport(ctx, a, ImportInput{Type: "customers", Content: custCSV})
	must(err)
	if pv.Invalid != 1 || pv.Rows[0].Errors[0] != "IMPORT_DUP_CODE" {
		t.Fatalf("duplikat pelanggan: %+v", pv)
	}
	if other, err := svc.Partners(ctx, b, "customer", MasterFilter{}, &Page{}); err != nil || len(other) != 0 {
		t.Fatalf("RLS pelanggan: %+v %v", other, err)
	}

	// --- izin: pembaca tidak boleh mengimpor COA (coa.create) ---
	vk, err := as.LoginEraya(ctx, "http://test", "w9view"+sfx, "w9view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	if _, err := svc.PreviewImport(ctx, viewer, ImportInput{Type: "coa", Content: coaCSV}); !errors.Is(err, company.ErrForbidden) {
		t.Fatalf("pembaca mengimpor COA: %v", err)
	}

	// --- saldo awal: seimbang -> draf pembuka; tidak seimbang -> ditolak tanpa menulis ---
	accts, err := svc.Accounts(ctx, a)
	must(err)
	codes := map[string]bool{}
	for _, x := range accts {
		codes[x.Code] = true
	}
	if !codes["1101"] || !codes["3101"] {
		t.Fatalf("templat jasa tak terduga: %v", codes)
	}
	openCSV := "account_code;debit;credit\r\n1101;1.500.000,00;0\r\n3101;0;1.500.000,00"
	pv, err = svc.PreviewImport(ctx, a, ImportInput{Type: "opening", Content: openCSV})
	must(err)
	if pv.Invalid != 0 || !pv.Balanced || pv.Debit != 150000000 || pv.Credit != 150000000 {
		t.Fatalf("pratinjau saldo awal: %+v", pv)
	}
	n, _, err = svc.CommitImport(ctx, a, ImportInput{Type: "opening", Content: openCSV})
	must(err)
	if n != 1 {
		t.Fatalf("commit saldo awal: %d", n)
	}
	year := time.Now().Year()
	op, err := svc.GetOpening(ctx, a, year)
	must(err)
	if op == nil || op.Total != 150000000 || op.Kind != "opening" {
		t.Fatalf("draf pembuka: %+v", op)
	}
	badOpen := "account_code;debit;credit\r\n1101;100;0\r\n3101;0;90"
	pv, err = svc.PreviewImport(ctx, a, ImportInput{Type: "opening", Content: badOpen})
	must(err)
	if pv.Invalid != 2 || pv.Balanced {
		t.Fatalf("pratinjau saldo awal tidak seimbang: %+v", pv)
	}
	if _, issues, err = svc.CommitImport(ctx, a, ImportInput{Type: "opening", Content: badOpen}); !errors.Is(err, ErrImportInvalidRows) || len(issues) != 2 {
		t.Fatalf("commit saldo awal tidak seimbang: %+v %v", issues, err)
	}
	op, err = svc.GetOpening(ctx, a, year)
	must(err)
	if op == nil || op.Total != 150000000 {
		t.Fatalf("saldo awal berubah setelah impor gagal: %+v", op)
	}

	// --- impor tidak dikenal ---
	if _, err := svc.PreviewImport(ctx, a, ImportInput{Type: "barang", Content: coaCSV}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("jenis impor tak dikenal: %v", err)
	}
}
