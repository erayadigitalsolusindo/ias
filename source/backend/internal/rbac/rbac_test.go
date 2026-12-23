package rbac

import (
	"slices"
	"testing"
)

func TestCandidates(t *testing.T) {
	if c := Candidates("sales", "/api/sales/invoices/abc"); !slices.Equal(c, []string{"sales", "sales.invoices"}) {
		t.Fatal(c)
	}
	if c := Candidates("sales", "/api/partners"); !slices.Contains(c, "sales.customers") || !slices.Contains(c, "sales") {
		t.Fatal(c)
	}
	if c := Candidates("settings", "/api/fx/tax-rates"); c[1] != "settings.tax" {
		t.Fatal(c)
	}
	for _, p := range []string{"receivables-aging", "receivables-card", "payables-aging", "payables-card"} {
		if c := Candidates("reports", "/api/reports/"+p); !slices.Equal(c, []string{"reports", "reports.subledger"}) {
			t.Fatal(p, c)
		}
	}
	if c := Candidates("members", "/api/company/roles/x/permissions"); c[1] != "members.roles" {
		t.Fatal(c)
	}
}

func TestEffective(t *testing.T) {
	e := Effective([]Perm2{{"sales", "view"}, {"purchase.bills", "edit"}})
	for _, w := range []Perm2{{"sales.invoices", "view"}, {"purchase", "edit"}, {"purchase.bills", "edit"}} {
		if !slices.Contains(e, w) {
			t.Fatal("missing", w)
		}
	}
	if slices.Contains(e, Perm2{"purchase.orders", "edit"}) {
		t.Fatal("leaf must not widen")
	}
}

func TestDefaultsAreLeaves(t *testing.T) {
	for _, p := range Defaults("staff") {
		if p.Module == "sales" {
			t.Fatal("parent in defaults")
		}
	}
	for _, r := range RoleKeys { // company.Create menyisipkan tiap baris sekali
		seen := map[Perm]bool{}
		for _, p := range Defaults(r) {
			if seen[p] {
				t.Fatal("izin ganda", r, p)
			}
			seen[p] = true
		}
		if want := r != "staff" && r != "viewer"; seen[Perm{"company.items", "delete"}] != want || seen[Perm{"company.warehouses", "create"}] != want {
			t.Fatal("izin barang/gudang", r)
		}
	}
	if !Valid(Perm{"sales.invoices", "create"}) {
		t.Fatal("leaf invalid")
	}
}
