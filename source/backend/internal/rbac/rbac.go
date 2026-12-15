// Package rbac: katalog modul × aksi dan peran bawaan tiap perusahaan.
package rbac

import "slices"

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

func Valid(p Perm) bool {
	return slices.Contains(Modules, p.Module) && slices.Contains(Actions, p.Action)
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

var business = []string{"coa", "journal", "banking", "sales", "purchase", "reports", "settings"}

// Defaults: izin awal tiap peran (dapat diubah per perusahaan kecuali owner).
func Defaults(key string) []Perm {
	switch key {
	case "owner":
		return grant(Modules, Actions...)
	case "admin":
		return slices.DeleteFunc(grant(Modules, Actions...), func(p Perm) bool { return p.Module == "company" && p.Action == "delete" })
	case "accountant":
		return slices.Concat(grant(business, Actions...), grant([]string{"company", "audit"}, "view"))
	case "staff":
		return slices.Concat(grant([]string{"banking", "sales", "purchase"}, "view", "create", "edit"),
			grant([]string{"company", "coa", "journal", "reports"}, "view"))
	case "viewer":
		return grant([]string{"company", "coa", "journal", "banking", "sales", "purchase", "reports"}, "view")
	}
	return nil
}
