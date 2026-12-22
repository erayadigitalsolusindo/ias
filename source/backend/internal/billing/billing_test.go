package billing

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/auth"
	"siak/internal/company"
	"siak/internal/config"
	"siak/internal/db"
	"siak/internal/ledger"
	"siak/internal/operator"
)

type nopMail struct{}

func (nopMail) Send(context.Context, string, string, string) error { return nil }

func TestBillingRules(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	future := time.Now().Add(time.Hour)
	if got := effective("trial", &past, nil); got != "past_due" {
		t.Fatalf("uji coba berakhir: %s", got)
	}
	if got := effective("trial", &future, nil); got != "trial" {
		t.Fatalf("uji coba berjalan: %s", got)
	}
	yesterday := time.Now().AddDate(0, 0, -2).Format("2006-01-02")
	tomorrow := time.Now().AddDate(0, 0, 2).Format("2006-01-02")
	if got := effective("active", nil, &yesterday); got != "past_due" {
		t.Fatalf("periode lewat: %s", got)
	}
	if got := effective("active", nil, &tomorrow); got != "active" {
		t.Fatalf("periode berjalan: %s", got)
	}
	if got := effective("canceled", &past, &yesterday); got != "canceled" {
		t.Fatalf("dibatalkan: %s", got)
	}

	p := Sandbox{}
	if p.Name() != "sandbox" || !p.Sandbox() {
		t.Fatal("penyedia sandbox")
	}
	c1, err := p.Charge(context.Background(), ChargeInput{Number: "INV/2026/0001", Amount: 1000})
	if err != nil {
		t.Fatal(err)
	}
	c2, _ := p.Charge(context.Background(), ChargeInput{Number: "INV/2026/0001"})
	if c1.Code != c2.Code || !strings.HasPrefix(c1.Code, "8808") || len(c1.Code) != 16 {
		t.Fatalf("kode sandbox: %+v %+v", c1, c2)
	}
	if !c1.ExpiresAt.After(time.Now()) {
		t.Fatal("kode sandbox harus punya masa berlaku")
	}
}

func TestW9Billing(t *testing.T) {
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
	svc := New(pool, Sandbox{})
	ops := operator.New(pool)
	sfx := time.Now().Format("150405.000000")
	key := "uji" + strings.ReplaceAll(sfx, ".", "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	mk := func(name string) auth.Claims {
		tk, err := as.LoginEraya(ctx, "http://test", "w9b"+name+sfx, "w9b"+name+sfx+"@example.com", name, true)
		must(err)
		cl, _ := as.ParseAccess(tk.Access)
		_, access, err := cs.Create(ctx, cl, company.CompanyInput{Name: "PT Billing " + name + " " + sfx})
		must(err)
		cl, _ = as.ParseAccess(access)
		return cl
	}
	owner, other := mk("owner"), mk("other")

	// --- uji coba otomatis 30 hari ---
	o, err := svc.Overview(ctx, owner)
	must(err)
	if o.Status != "trial" || o.Plan.Key != "trial" || o.TrialEndsAt == nil || o.TrialDaysLeft < 29 || o.TrialDaysLeft > 30 {
		t.Fatalf("uji coba: %+v", o)
	}
	if !o.Sandbox || o.Provider != "sandbox" || len(o.Plans) < 3 || o.Companies != 1 || o.Users != 1 {
		t.Fatalf("ringkasan langganan: %+v", o)
	}
	var dasar Plan
	for _, p := range o.Plans {
		if p.Key == "dasar" {
			dasar = p
		}
	}
	if dasar.ID.String() == "" || dasar.Price != 333000_00 {
		t.Fatalf("paket dasar: %+v", dasar)
	}

	// --- faktur langganan + pembayaran sandbox ---
	if _, err := svc.Subscribe(ctx, other, SubscribeInput{PlanID: uuid.Nil}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("paket kosong harus ditolak: %v", err)
	}
	inv, err := svc.Subscribe(ctx, owner, SubscribeInput{PlanID: dasar.ID})
	must(err)
	if inv.Status != "issued" || inv.Amount != 333000_00 || inv.Months != 1 || !strings.HasPrefix(inv.Number, "INV/") || inv.PlanName != "Dasar" {
		t.Fatalf("faktur: %+v", inv)
	}
	inv, err = svc.Pay(ctx, owner, inv.ID)
	must(err)
	if inv.Provider != "sandbox" || len(inv.PaymentCode) != 16 || inv.PaymentExpiresAt == nil {
		t.Fatalf("kode bayar: %+v", inv)
	}
	inv, err = svc.SimulatePaid(ctx, owner, inv.ID)
	must(err)
	if inv.Status != "paid" || inv.PaidAt == nil {
		t.Fatalf("faktur lunas: %+v", inv)
	}
	o, err = svc.Overview(ctx, owner)
	must(err)
	if o.Status != "active" || o.Plan.Key != "dasar" || o.PeriodStart == nil || o.PeriodEnd == nil {
		t.Fatalf("langganan aktif: %+v", o)
	}
	if _, err = svc.SimulatePaid(ctx, owner, inv.ID); !errors.Is(err, ErrInvalid) {
		t.Fatalf("faktur lunas dibayar dua kali: %v", err)
	}

	// --- isolasi organisasi: faktur organisasi lain tidak terlihat ---
	if _, err = svc.Pay(ctx, other, inv.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("faktur lintas organisasi: %v", err)
	}
	if oo, err := svc.Overview(ctx, other); err != nil || oo.Status != "trial" {
		t.Fatalf("ringkasan organisasi lain: %+v %v", oo, err)
	}

	// --- batas paket: dasar = 1 perusahaan ---
	if _, _, err = cs.Create(ctx, owner, company.CompanyInput{Name: "PT Kedua"}); !errors.Is(err, company.ErrPlanLimit) {
		t.Fatalf("batas perusahaan: %v", err)
	}

	// --- on-premise (PAYMENT_PROVIDER=off): langganan habis pun tidak membatasi, menu langganan hilang ---
	_, err = pool.Exec(ctx, `UPDATE subscriptions s SET status = 'canceled' FROM companies c WHERE c.organization_id = s.organization_id AND c.id = $1`, other.Company)
	must(err)
	if _, _, err = cs.Create(ctx, other, company.CompanyInput{Name: "PT Habis"}); !errors.Is(err, company.ErrPlanExpired) {
		t.Fatalf("langganan habis: %v", err)
	}
	offCfg := cfg
	offCfg.PaymentProvider = "off"
	offAuth := auth.New(pool, nopMail{}, offCfg)
	off := company.New(pool, offAuth, nopMail{}, offCfg)
	_, _, err = off.Create(ctx, other, company.CompanyInput{Name: "PT Onprem"})
	must(err)
	var viewer uuid.UUID
	must(db.WithCompany(ctx, pool, other.Company, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `SELECT id FROM roles WHERE company_id = $1 AND key = 'viewer'`, other.Company).Scan(&viewer)
	}))
	if err = cs.Invite(ctx, other, "onprem"+sfx+"@example.com", viewer); !errors.Is(err, company.ErrPlanExpired) {
		t.Fatalf("undang saat langganan habis: %v", err)
	}
	must(off.Invite(ctx, other, "onprem"+sfx+"@example.com", viewer))
	hasBilling := func(a *auth.Service) bool {
		_, perms, err := a.Permissions(ctx, other)
		must(err)
		for _, p := range perms {
			if p["module"] == "settings.billing" {
				return true
			}
		}
		return false
	}
	if !hasBilling(as) || hasBilling(offAuth) {
		t.Fatal("menu langganan harus tampil normal dan hilang di on-premise")
	}

	// --- izin: anggota perusahaan tanpa peran organisasi tidak boleh mengubah langganan ---
	ak, err := as.LoginEraya(ctx, "http://test", "w9bacc"+sfx, "w9bacc"+sfx+"@example.com", "akuntan", true)
	must(err)
	acc, _ := as.ParseAccess(ak.Access)
	acc.Company = owner.Company
	must(db.WithCompany(ctx, pool, owner.Company, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO company_members (company_id, account_id, role_id)
			SELECT $1, $2, id FROM roles WHERE company_id = $1 AND key = 'accountant'`, owner.Company, acc.Account)
		return err
	}))
	if _, err = svc.Subscribe(ctx, acc, SubscribeInput{PlanID: dasar.ID}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("akuntan mengubah langganan: %v", err)
	}
	if _, err = svc.Overview(ctx, acc); err != nil {
		t.Fatalf("akuntan melihat langganan: %v", err)
	}

	// --- operator: kelola paket + audit + daftar tenant ---
	pid, err := ops.SavePlan(ctx, owner.Account, operator.PlanInput{
		Key: key, Name: "Paket Uji", Price: ledger.Money(50_000_00), PeriodMonths: 1,
		MaxCompanies: 2, MaxUsers: 3, Features: []string{"uji"}, Sort: 90,
	})
	must(err)
	plans, err := ops.Plans(ctx)
	must(err)
	found := false
	for _, p := range plans {
		if p.ID == pid {
			found = p.Key == key && p.Price == 50_000_00 && p.MaxCompanies == 2
		}
	}
	if !found {
		t.Fatalf("paket operator tidak tersimpan: %+v", plans)
	}
	active := false
	if _, err = ops.SavePlan(ctx, owner.Account, operator.PlanInput{ID: &pid, Key: key, Name: "Paket Uji 2", Price: 0,
		PeriodMonths: 1, MaxCompanies: 2, MaxUsers: 3, Active: &active, Sort: 90}); err != nil {
		t.Fatal(err)
	}
	if _, err = ops.SavePlan(ctx, owner.Account, operator.PlanInput{Key: "x", Name: "", PeriodMonths: 1}); !errors.Is(err, operator.ErrInvalid) {
		t.Fatalf("paket tidak valid: %v", err)
	}
	audit, err := ops.Audit(ctx, nil, 10)
	must(err)
	if len(audit) == 0 || audit[0].Action != "plan.update" {
		t.Fatalf("audit operator: %+v", audit)
	}
	tenants, err := ops.Tenants(ctx, nil)
	must(err)
	mine := false
	for _, tn := range tenants {
		if tn.Name == o.Organization {
			mine = tn.Companies == 1 && tn.PlanName != nil && *tn.PlanName == "Dasar"
		}
	}
	if !mine {
		t.Fatalf("tenant tidak muncul/status salah: %+v", tenants)
	}
}
