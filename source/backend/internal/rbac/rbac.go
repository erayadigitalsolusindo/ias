// Package rbac: katalog modul × aksi dan peran bawaan tiap perusahaan.
package rbac

import (
	"context"
	"slices"
	"strings"
)

var (
	Modules = []string{"company", "members", "audit", "coa", "journal", "banking", "sales", "purchase", "reports", "settings"}
	Actions = []string{"view", "create", "edit", "delete", "approve"}
)

type Perm struct{ Module, Action string }

// Perm2 = bentuk JSON dari Perm.
type Perm2 struct {
	Module string `json:"module"`
	Action string `json:"action"`
}

// Leaf = submenu yang bisa diberi izin sendiri. Acts: v=view c=create e=edit d=delete a=approve. Paths = awalan URL API-nya.
type Leaf struct {
	Key   string   `json:"key"`
	Acts  string   `json:"acts"`
	Paths []string `json:"-"`
}
type Group struct {
	Module string `json:"module"`
	Leaves []Leaf `json:"leaves"`
}

// Tree: modul → submenu. Izin disimpan per submenu ("sales.invoices:create"). Baris lama bermodul induk ("sales:view")
// tetap berlaku sebagai "semua submenu"; izin induk turunan = punya salah satu submenu.
var Tree = []Group{
	{"company", []Leaf{{"company.profile", "ve", []string{"/api/company"}}, {"company.items", "vced", []string{"/api/items", "/api/item-categories", "/api/units"}}, {"company.warehouses", "vced", []string{"/api/warehouses"}}}},
	{"members", []Leaf{{"members.users", "vced", []string{"/api/company/members", "/api/company/invitations"}}, {"members.roles", "ve", []string{"/api/company/roles"}}}},
	{"audit", []Leaf{{"audit", "v", []string{"/api/company/activity"}}}},
	{"coa", []Leaf{{"coa.accounts", "vced", []string{"/api/accounts", "/api/import"}}, {"coa.costcenters", "vced", []string{"/api/cost-centers"}}}},
	{"journal", []Leaf{{"journal.entries", "vceda", []string{"/api/journals", "/api/journal-templates"}}, {"journal.opening", "vce", []string{"/api/opening"}}, {"journal.periods", "vceda", []string{"/api/periods", "/api/closing"}}, {"journal.equity", "vced", []string{"/api/equity", "/api/shareholders"}}, {"journal.financing", "vced", []string{"/api/financing"}}}},
	{"banking", []Leaf{{"banking.transactions", "vced", []string{"/api/banking"}}, {"banking.accounts", "vced", []string{"/api/bank-accounts", "/api/banking/accounts"}}}},
	{"sales", []Leaf{{"sales.customers", "vced", nil}, {"sales.quotes", "vced", []string{"/api/sales/quotes"}}, {"sales.invoices", "vced", []string{"/api/sales/invoices", "/api/sales/credit-notes"}}, {"sales.receipts", "vced", []string{"/api/sales/receipts"}}, {"sales.tax", "vced", []string{"/api/tax/out", "/api/tax/spt", "/api/tax/coretax", "/api/tax/calendar", "/api/tax/returns", "/api/tax/serials", "/api/tax/umkm", "/api/tax/profile", "/api/tax/compliance"}}, {"sales.settings", "ve", []string{"/api/sales/settings"}}}},
	{"purchase", []Leaf{{"purchase.suppliers", "vced", nil}, {"purchase.orders", "vced", []string{"/api/purchase/orders"}}, {"purchase.bills", "vced", []string{"/api/purchase/bills", "/api/purchase/debit-notes"}}, {"purchase.payments", "vced", []string{"/api/purchase/payments"}}, {"purchase.expenses", "vced", []string{"/api/purchase/expenses"}}, {"purchase.tax", "vced", []string{"/api/tax/in", "/api/tax/withholding"}}, {"purchase.payroll", "vced", []string{"/api/payroll"}}, {"purchase.assets", "vced", []string{"/api/assets"}}, {"purchase.prepayments", "vced", []string{"/api/prepayments"}}, {"purchase.stock", "vced", []string{"/api/stock"}}, {"purchase.settings", "ve", []string{"/api/purchase/settings"}}}},
	{"reports", []Leaf{{"reports.financial", "vcd", []string{"/api/reports/journal", "/api/reports/trial-balance", "/api/reports/income", "/api/reports/balance-sheet", "/api/reports/cash-flow", "/api/reports/ledger", "/api/reports/equity-changes", "/api/reports/budget", "/api/reports/expenses", "/api/reports/custom", "/api/reports/saved", "/api/budgets", "/api/fx/balances", "/api/fx/differences"}}, {"reports.subledger", "v", []string{"/api/reports/receivables-aging", "/api/reports/receivables-card", "/api/reports/payables-aging", "/api/reports/payables-card", "/api/reports/sales", "/api/reports/item-sales", "/api/reports/purchases", "/api/reports/subledger-recon", "/api/reports/tax-recap"}}, {"reports.inventory", "v", []string{"/api/reports/stock-card", "/api/reports/inventory-value", "/api/reports/consignment"}}, {"reports.group", "v", []string{"/api/group"}}}},
	{"settings", []Leaf{{"settings.tax", "ve", []string{"/api/fx/tax-rates"}}, {"settings.currency", "vcea", []string{"/api/fx"}}, {"settings.numbering", "ve", []string{"/api/settings/numbering", "/api/settings/journal-prefix"}}, {"settings.billing", "ve", []string{"/api/billing"}}, {"settings.api", "vcdea", []string{"/api/settings/api-keys", "/api/settings/webhooks", "/api/settings/webhook-deliveries"}}, {"settings.inventory", "ve", []string{"/api/inventory/settings"}}}},
}

func children(module string) (out []string) {
	for _, g := range Tree {
		if g.Module == module {
			for _, l := range g.Leaves {
				out = append(out, l.Key)
			}
		}
	}
	return
}

// parentOf: modul induk dari kunci submenu ("" bila bukan submenu).
func parentOf(leaf string) string {
	for _, g := range Tree {
		for _, l := range g.Leaves {
			if l.Key == leaf {
				return g.Module
			}
		}
	}
	return ""
}

// Candidates: baris izin yang boleh meloloskan (module, action) untuk permintaan ke path.
// Path dikenal → submenu itu (+ baris induk lama). Tidak dikenal → induk atau submenu mana pun.
func Candidates(module, path string) []string {
	best, bl := "", 0
	for _, g := range Tree {
		if g.Module != module {
			continue
		}
		for _, l := range g.Leaves {
			for _, p := range l.Paths {
				if (path == p || strings.HasPrefix(path, p+"/")) && len(p) > bl {
					best, bl = l.Key, len(p)
				}
			}
		}
	}
	if best != "" {
		return []string{module, best}
	}
	return append([]string{module}, children(module)...)
}

// SupportDenied: akses dukungan sementara tidak boleh meninggalkan akses tetap (anggota, peran, kunci API, webhook).
func SupportDenied(module, action string) bool {
	return action != "view" && (module == "members" || strings.HasPrefix(module, "members.") || module == "settings.api")
}

type pathKey struct{}

func WithPath(ctx context.Context, p string) context.Context { return context.WithValue(ctx, pathKey{}, p) }
func pathOf(ctx context.Context) string                      { s, _ := ctx.Value(pathKey{}).(string); return s }

// Platforms: perangkat yang bisa dibatasi per anggota.
var Platforms = []string{"desktop", "web", "mobile"}

type platformKey struct{}

// WithPlatform menyimpan perangkat pemanggil, dibaca dari User-Agent.
// shortcut: User-Agent bisa dipalsukan pengguna yang paham teknis; pakai sertifikat perangkat bila butuh larangan mutlak.
func WithPlatform(ctx context.Context, userAgent string) context.Context {
	p := "web"
	switch {
	case strings.Contains(userAgent, "IASkuDesktop"): // src-tauri/tauri.conf.json
		p = "desktop"
	case strings.Contains(userAgent, "Mobi"), strings.Contains(userAgent, "Android"):
		p = "mobile"
	}
	return context.WithValue(ctx, platformKey{}, p)
}

// PlatformCtx mengembalikan "" di luar permintaan HTTP (pekerjaan latar, test): tidak dibatasi.
func PlatformCtx(ctx context.Context) string { s, _ := ctx.Value(platformKey{}).(string); return s }

func CandidatesCtx(ctx context.Context, module string) []string {
	return Candidates(module, pathOf(ctx))
}

// Effective memperluas izin tersimpan: baris induk → semua submenu; submenu → induk turunan (untuk cek menu di UI).
func Effective(in []Perm2) []Perm2 {
	seen := map[Perm2]bool{}
	var out []Perm2
	add := func(p Perm2) {
		if !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	for _, p := range in {
		add(p)
		for _, c := range children(p.Module) {
			add(Perm2{c, p.Action})
		}
		if par := parentOf(p.Module); par != "" {
			add(Perm2{par, p.Action})
		}
	}
	return out
}

func Valid(p Perm) bool {
	return (slices.Contains(Modules, p.Module) || parentOf(p.Module) != "") && slices.Contains(Actions, p.Action)
}

func grant(modules []string, actions ...string) (out []Perm) {
	for _, m := range modules {
		for _, a := range actions {
			out = append(out, Perm{m, a})
		}
	}
	return out
}

// RoleKeys urut dari paling berhak. Kunci peran dipakai UI untuk terjemahan (role.<key>).
var RoleKeys = []string{"owner", "admin", "accountant", "staff", "viewer"}

// masterLeaves: data master di bawah modul company yang juga dikelola admin dan akuntan.
var masterLeaves = []string{"company.items", "company.warehouses"}

var business = []string{"coa", "journal", "banking", "sales", "purchase", "reports", "settings"}

// Defaults: izin awal tiap peran (dapat diubah per perusahaan kecuali owner).
func Defaults(key string) (out []Perm) {
	for _, p := range defaults(key) {
		ls := children(p.Module)
		if len(ls) == 0 {
			ls = []string{p.Module}
		}
		for _, l := range ls {
			out = append(out, Perm{l, p.Action})
		}
	}
	return
}

func defaults(key string) []Perm {
	switch key {
	case "owner":
		return grant(Modules, Actions...)
	case "admin":
		return append(slices.DeleteFunc(grant(Modules, Actions...), func(p Perm) bool { return p.Module == "company" && p.Action == "delete" }), grant(masterLeaves, "delete")...)
	case "accountant":
		return slices.Concat(grant(business, Actions...), grant([]string{"company", "audit"}, "view"), grant(masterLeaves, "create", "edit", "delete"))
	case "staff":
		return slices.Concat(grant([]string{"banking", "sales", "purchase"}, "view", "create", "edit"),
			grant([]string{"company", "coa", "journal", "reports"}, "view"))
	case "viewer":
		return grant([]string{"company", "coa", "journal", "banking", "sales", "purchase", "reports"}, "view")
	}
	return nil
}
