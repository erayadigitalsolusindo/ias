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
	"siak/internal/rbac"
)

// Master barang/jasa, profil pajak (NITKU, gerbang tax_enabled), aturan pajak, penomoran, lewat role aplikasi (RLS).
func TestW11MasterTaxNumbering(t *testing.T) {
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
	mk := func(name string, npwp *string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w11"+name+sfx, "w11"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT W11 " + name, NPWP: npwp})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	npwp := "1234567890123456"
	a, b := mk("a", &npwp), mk("b", nil)
	must(svc.ApplyTemplate(ctx, a, "jasa"))

	// --- satuan, kategori, barang/jasa: RLS + validasi + FK
	u, err := svc.SaveUnit(ctx, a, nil, UnitInput{Code: "PCS", Name: "Buah"})
	must(err)
	_, err = svc.SaveUnit(ctx, a, nil, UnitInput{Code: "PCS", Name: "Dobel"})
	if !company.IsUniqueViolation(err) {
		t.Fatalf("duplicate unit: %v", err)
	}
	_, err = svc.SaveUnit(ctx, a, nil, UnitInput{Code: "", Name: "x"})
	is(err, ErrInvalid, "empty unit code")
	cat, err := svc.SaveCategory(ctx, a, nil, "Makanan")
	must(err)
	it, err := svc.SaveItem(ctx, a, nil, ItemInput{Code: "B-1", Name: "Kopi", Kind: "goods", UnitID: &u, CategoryID: &cat, SalePrice: 1500050, BuyPrice: 1000000})
	must(err)
	_, err = svc.SaveItem(ctx, a, nil, ItemInput{Code: "B-2", Name: "X", Kind: "bogus"})
	is(err, ErrInvalid, "bad kind")
	_, err = svc.SaveItem(ctx, a, nil, ItemInput{Code: "B-2", Name: "X", Kind: "service", SalePrice: -1})
	is(err, ErrInvalid, "negative price")
	_, err = svc.SaveItem(ctx, b, nil, ItemInput{Code: "B-9", Name: "Intip", Kind: "goods", UnitID: &u})
	is(err, ErrInvalid, "other tenant's unit")
	l, err := svc.Items(ctx, a, MasterFilter{}, &Page{})
	must(err)
	if len(l) != 1 || l[0].SalePrice != 1500050 || l[0].BuyPrice != 1000000 || l[0].UnitID == nil || *l[0].UnitID != u {
		t.Fatalf("items: %+v", l)
	}
	if lb, _ := svc.Items(ctx, b, MasterFilter{}, &Page{}); len(lb) != 0 {
		t.Fatal("tenant b sees tenant a items")
	}
	is(svc.DeleteUnit(ctx, a, u), ErrInUse, "unit in use")
	is(svc.DeleteCategory(ctx, b, cat), ErrNotFound, "other tenant's category")
	off := false
	_, err = svc.SaveItem(ctx, a, &it, ItemInput{Code: "B-1", Name: "Kopi Bubuk", Kind: "goods", UnitID: &u, Active: &off})
	must(err)
	if l, _ = svc.Items(ctx, a, MasterFilter{}, &Page{}); l[0].Name != "Kopi Bubuk" || l[0].Active || l[0].SalePrice != 0 {
		t.Fatalf("item update: %+v", l[0])
	}
	_, err = svc.SaveItem(ctx, b, &it, ItemInput{Code: "B-1", Name: "Hack", Kind: "goods"})
	is(err, ErrNotFound, "update other tenant's item")
	must(svc.DeleteItem(ctx, a, it))
	must(svc.DeleteUnit(ctx, a, u))

	// --- izin: pembaca membaca master, tidak menulis
	vk, err := as.LoginEraya(ctx, "http://test", "w11view"+sfx, "w11view"+sfx+"@example.com", "viewer", true)
	must(err)
	viewer, _ := as.ParseAccess(vk.Access)
	viewer.Company = a.Company
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'viewer'`, a.Company, viewer.Account)
		return err
	}))
	_, err = svc.Items(ctx, viewer, MasterFilter{}, &Page{})
	must(err)
	_, err = svc.SaveItem(ctx, viewer, nil, ItemInput{Code: "V", Name: "V", Kind: "goods"})
	is(err, company.ErrForbidden, "viewer writes item")
	is(svc.SaveTaxProfile(ctx, viewer, TaxProfileInput{}), company.ErrForbidden, "viewer writes tax profile")
	// submenu barang cukup untuk barang, tidak untuk gudang; izin pengaturan lain tidak membuka barang
	onlyPerm := func(module string) {
		must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `DELETE FROM role_permissions p USING roles r WHERE r.id = p.role_id AND r.key = 'viewer'`); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, `INSERT INTO role_permissions (role_id, company_id, module, action) SELECT id, $1, $2, 'create' FROM roles WHERE key = 'viewer'`, a.Company, module)
			return err
		}))
	}
	itemsCtx, whCtx := rbac.WithPath(ctx, "/api/items"), rbac.WithPath(ctx, "/api/warehouses")
	onlyPerm("company.items")
	_, err = svc.SaveItem(itemsCtx, viewer, nil, ItemInput{Code: "V", Name: "V", Kind: "goods"})
	must(err)
	_, err = svc.SaveWarehouse(whCtx, viewer, nil, WarehouseInput{Code: "V", Name: "V"})
	is(err, company.ErrForbidden, "izin barang membuka gudang")
	onlyPerm("settings.currency")
	_, err = svc.SaveItem(itemsCtx, viewer, nil, ItemInput{Code: "V2", Name: "V2", Kind: "goods"})
	is(err, company.ErrForbidden, "izin mata uang membuka barang")

	// --- pajak: perusahaan tanpa NPWP ditolak; dengan NPWP, NITKU harus 22 digit berawalan NPWP
	p, err := svc.TaxProfile(ctx, b)
	must(err)
	if p.TaxEnabled {
		t.Fatal("tax must be disabled without NPWP")
	}
	nit := "1234567890123456000001"
	is(svc.SaveTaxProfile(ctx, b, TaxProfileInput{NITKU: &nit}), ErrTaxDisabled, "no npwp")
	_, _, err = svc.TaxRef(ctx, b)
	is(err, ErrTaxDisabled, "tax ref without npwp")
	for _, bad := range []string{"123", "9999999999999999000001", "12345678901234560000AB"} {
		bad := bad
		is(svc.SaveTaxProfile(ctx, a, TaxProfileInput{NITKU: &bad}), ErrInvalid, "nitku "+bad)
	}
	addr, since := "Jl. Uji 1", "2024-03-01"
	must(svc.SaveTaxProfile(ctx, a, TaxProfileInput{NITKU: &nit, TaxAddress: &addr, PKPSince: &since}))
	p, err = svc.TaxProfile(ctx, a)
	must(err)
	if !p.TaxEnabled || p.NITKU == nil || *p.NITKU != nit || p.PKPSince == nil || *p.PKPSince != since {
		t.Fatalf("profile: %+v", p)
	}
	rules, codes, err := svc.TaxRef(ctx, a)
	must(err)
	var ppn *TaxCode
	for i := range codes {
		if codes[i].Code == "PPN_STD" {
			ppn = &codes[i]
		}
	}
	if len(rules) < 5 || ppn == nil || ppn.Rate != "12.0000" || ppn.BaseNum != 11 || ppn.BaseDen != 12 {
		t.Fatalf("tax ref: %d rules, ppn %+v", len(rules), ppn)
	}

	// --- penomoran: awalan per jenis, nomor berikutnya mengikuti awalan baru
	nums, err := svc.Numbering(ctx, a, time.Now().Year())
	must(err)
	if len(nums) != len(DocTypes) || nums[0].DocType != "journal" || nums[0].Prefix != "JU" {
		t.Fatalf("numbering: %+v", nums)
	}
	is(svc.SetNumbering(ctx, a, "bogus", "X", 2026), ErrInvalid, "bad doc type")
	is(svc.SetNumbering(ctx, a, "sales_invoice", "bad prefix!", 2026), ErrInvalid, "bad prefix")
	must(svc.SetNumbering(ctx, a, "sales_invoice", "FJ", time.Now().Year()))
	var n1, n2, nb string
	must(db.WithCompany(ctx, pool, a.Company, func(tx pgx.Tx) (e error) {
		if n1, e = nextNumber(ctx, tx, a.Company, "sales_invoice", 2026); e != nil {
			return
		}
		n2, e = nextNumber(ctx, tx, a.Company, "sales_invoice", 2026)
		return
	}))
	must(db.WithCompany(ctx, pool, b.Company, func(tx pgx.Tx) (e error) {
		nb, e = nextNumber(ctx, tx, b.Company, "sales_invoice", 2026)
		return
	}))
	if n1 != "FJ/2026/0001" || n2 != "FJ/2026/0002" || nb != "INV/2026/0001" {
		t.Fatalf("numbers: %s %s %s", n1, n2, nb)
	}
	_ = uuid.Nil
}
