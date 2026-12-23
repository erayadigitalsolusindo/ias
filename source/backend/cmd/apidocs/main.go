// apidocs membaca kode sumber (tanpa menjalankan server) dan menulis kontrak semua endpoint HTTP untuk halaman
// Referensi API: parameter query, badan permintaan, bentuk respons, izin, dan kode galat.
// Jalankan dari source/backend setelah mengubah rute/tipe: go run ./cmd/apidocs
// Penjelasan manusia tiap endpoint ditulis di source/web/src/lib/apidocs.ts.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"siak/internal/rbac"
)

const outFile = "../web/src/lib/apidocs.gen.json"

type Field struct {
	Name string `json:"name"`
	Type string `json:"type"` // string|uuid|money|integer|number|boolean|date|month|datetime|object|any|{Nama tipe}, akhiran [] = larik
	Opt  bool   `json:"opt,omitempty"`
	Note string `json:"note,omitempty"`
}

type Response struct {
	Status int     `json:"status"`
	Type   string  `json:"type,omitempty"`
	Fields []Field `json:"fields,omitempty"`
}

type APIError struct {
	Status int    `json:"status"`
	Code   string `json:"code"`
}

type Endpoint struct {
	Method    string     `json:"method"`
	Path      string     `json:"path"`
	Auth      string     `json:"auth"` // key | bearer | operator | public
	Scope     string     `json:"scope,omitempty"`
	Perms     []string   `json:"perms,omitempty"`
	Query     []Field    `json:"query,omitempty"`
	Body      string     `json:"body,omitempty"`
	Fields    []Field    `json:"fields,omitempty"` // badan dari struct anonim
	Responses []Response `json:"responses"`
	Errors    []APIError `json:"errors,omitempty"`
}

type Docs struct {
	Endpoints []Endpoint         `json:"endpoints"`
	Types     map[string][]Field `json:"types"`
}

type fn struct {
	body *ast.BlockStmt
	typ  *ast.FuncType
	pkg  *types.Package
	doc  string
}

type gen struct {
	fset  *token.FileSet
	info  *types.Info
	fns   map[*types.Func]*fn
	lits  map[types.Object]*ast.FuncLit // day := func(k string) ... di dalam handler
	notes map[token.Pos]string          // posisi nama field → komentar di baris yang sama
	errs  map[types.Object]string
	types map[string][]Field
	names map[string]*types.Named
}

func main() {
	b, err := generate(".")
	if err == nil {
		err = os.WriteFile(outFile, b, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(dir string) ([]byte, error) {
	g := &gen{fset: token.NewFileSet(), fns: map[*types.Func]*fn{}, lits: map[types.Object]*ast.FuncLit{}, notes: map[token.Pos]string{}, errs: map[types.Object]string{}, types: map[string][]Field{}, names: map[string]*types.Named{},
		info: &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{}}}
	files, err := g.load(dir)
	if err != nil {
		return nil, err
	}
	var eps []Endpoint
	for _, f := range files {
		eps = append(eps, g.routes(f, "")...)
	}
	slices.SortFunc(eps, func(a, b Endpoint) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		order := "GET POST PUT PATCH DELETE"
		return strings.Index(order, a.Method) - strings.Index(order, b.Method)
	})
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	err = enc.Encode(Docs{eps, g.types})
	return buf.Bytes(), err
}

// load memeriksa tipe semua paket siak/internal; paket luar diambil dari data ekspor kompilator.
func (g *gen) load(dir string) (files []ast.Node, err error) {
	cmd := exec.Command("go", "list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export", "./internal/...")
	cmd.Dir, cmd.Stderr = dir, os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	exports, local := map[string]string{}, map[string]*types.Package{}
	gc := importer.ForCompiler(g.fset, "gc", func(p string) (io.ReadCloser, error) { return os.Open(exports[p]) })
	conf := types.Config{Importer: importFunc(func(p string) (*types.Package, error) {
		if l := local[p]; l != nil {
			return l, nil
		}
		return gc.Import(p)
	})}
	for dec := json.NewDecoder(bytes.NewReader(out)); dec.More(); { // -deps: dependensi selalu lebih dulu
		var p struct {
			ImportPath, Dir, Export string
			GoFiles                 []string
		}
		if err := dec.Decode(&p); err != nil {
			return nil, err
		}
		exports[p.ImportPath] = p.Export
		if !strings.HasPrefix(p.ImportPath, "siak/") {
			continue
		}
		var asts []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(g.fset, filepath.Join(p.Dir, name), nil, parser.ParseComments)
			if err != nil {
				return nil, err
			}
			asts = append(asts, f)
			files = append(files, f)
		}
		pkg, err := conf.Check(p.ImportPath, g.fset, asts, g.info)
		if err != nil {
			return nil, err
		}
		local[p.ImportPath] = pkg
		for _, f := range asts {
			g.index(f, pkg)
		}
	}
	return files, nil
}

type importFunc func(string) (*types.Package, error)

func (f importFunc) Import(p string) (*types.Package, error) { return f(p) }

func (g *gen) index(f *ast.File, pkg *types.Package) {
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncDecl:
			if o, ok := g.info.Defs[n.Name].(*types.Func); ok && n.Body != nil {
				g.fns[o] = &fn{n.Body, n.Type, pkg, n.Doc.Text()}
			}
		case *ast.AssignStmt:
			if l, ok := n.Rhs[0].(*ast.FuncLit); ok {
				if id, ok := n.Lhs[0].(*ast.Ident); ok {
					g.lits[g.info.Defs[id]] = l
				}
			}
		case *ast.Field:
			for _, id := range n.Names {
				g.notes[id.Pos()] = strings.TrimSpace(n.Comment.Text())
			}
		case *ast.ValueSpec: // var ErrX = errors.New("KODE")
			for i, id := range n.Names {
				if i < len(n.Values) {
					if c, ok := n.Values[i].(*ast.CallExpr); ok && len(c.Args) == 1 && types.ExprString(c.Fun) == "errors.New" {
						g.errs[g.info.Defs[id]] = g.str(c.Args[0])
					}
				}
			}
		}
		return true
	})
}

func (g *gen) str(e ast.Expr) string {
	if v := g.info.Types[e].Value; v != nil && v.Kind() == constant.String {
		return constant.StringVal(v)
	}
	return ""
}

func (g *gen) routes(root ast.Node, prefix string) (out []Endpoint) {
	ast.Inspect(root, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || len(c.Args) != 2 || g.info.TypeOf(sel.X) == nil || g.info.TypeOf(sel.X).String() != "github.com/go-chi/chi/v5.Router" && g.info.TypeOf(sel.X).String() != "*github.com/go-chi/chi/v5.Mux" {
			return true
		}
		path := g.str(c.Args[0])
		switch sel.Sel.Name {
		case "Route":
			out = append(out, g.routes(c.Args[1].(*ast.FuncLit).Body, prefix+path)...)
			return false
		case "Get", "Post", "Put", "Patch", "Delete":
			path = prefix + path
			if len(path) > 1 {
				path = strings.TrimSuffix(path, "/")
			}
			scope := ""
			if w, ok := sel.X.(*ast.CallExpr); ok { // r.With(need("scope")).Get(...)
				if m, ok := w.Args[0].(*ast.CallExpr); ok {
					scope = g.str(m.Args[0])
				}
			}
			out = append(out, g.endpoint(strings.ToUpper(sel.Sel.Name), path, scope, c.Args[1]))
		}
		return true
	})
	return
}

func authOf(path string) string {
	switch {
	case strings.HasPrefix(path, "/api/v1/"):
		return "key"
	case strings.HasPrefix(path, "/api/operator"):
		return "operator"
	case strings.HasPrefix(path, "/api/auth/"), strings.HasPrefix(path, "/api/brand"), !strings.HasPrefix(path, "/api/"):
		return "public"
	}
	return "bearer"
}

// env: nilai argumen yang diikat ke parameter saat menelusuri fungsi pembantu.
type env map[types.Object]bound
type bound struct {
	e   ast.Expr
	env env
}

type walker struct {
	*gen
	ep      *Endpoint
	seen    map[ast.Node]bool
	handler bool // masih di lapisan HTTP (query, badan, respons); false = service (izin, galat)
}

func (g *gen) endpoint(method, path, scope string, h ast.Expr) Endpoint {
	ep := Endpoint{Method: method, Path: path, Auth: authOf(path), Scope: scope}
	w := &walker{gen: g, ep: &ep, seen: map[ast.Node]bool{}, handler: true}
	switch h := h.(type) {
	case *ast.FuncLit:
		w.walk(h.Body, env{})
	case *ast.CallExpr: // h.stockDoc("opname")
		w.call(h, env{})
	default:
		if f := g.callee(h); f != nil {
			w.walk(f.body, env{})
		}
	}
	slices.SortFunc(ep.Responses, func(a, b Response) int { return a.Status - b.Status })
	slices.SortFunc(ep.Errors, func(a, b APIError) int {
		if a.Status != b.Status {
			return a.Status - b.Status
		}
		return strings.Compare(a.Code, b.Code)
	})
	slices.Sort(ep.Perms)
	if ep.Responses == nil {
		ep.Responses = []Response{}
	}
	return ep
}

func (g *gen) callee(e ast.Expr) *fn {
	if o := g.funcOf(e); o != nil {
		return g.fns[o.Origin()]
	}
	return nil
}

func (g *gen) funcOf(e ast.Expr) *types.Func {
	switch e := ast.Unparen(e).(type) {
	case *ast.Ident:
		o, _ := g.info.Uses[e].(*types.Func)
		return o
	case *ast.SelectorExpr:
		o, _ := g.info.Uses[e.Sel].(*types.Func)
		return o
	case *ast.IndexExpr:
		return g.funcOf(e.X)
	}
	return nil
}

func (w *walker) resolve(e ast.Expr, v env) (ast.Expr, env) {
	for {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return e, v
		}
		b, ok := v[w.info.Uses[id]]
		if !ok {
			return e, v
		}
		e, v = b.e, b.env
	}
}

func (w *walker) constStr(e ast.Expr, v env) string { e, _ = w.resolve(e, v); return w.str(e) }

// Pembantu galat: kodenya dibaca dari pemanggilnya, isinya tidak ditelusuri.
var errHelpers = []string{"fail", "mapErr", "apiErr", "ErrStatus", "isDomain", "Is", "As"}

func (w *walker) walk(n ast.Node, v env) {
	if w.seen[n] && !w.handler {
		return
	}
	w.seen[n] = true
	ast.Inspect(n, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			return w.call(n, v)
		case *ast.IndexExpr: // q["action"]: parameter yang boleh diulang
			if t := w.info.TypeOf(n.X); w.handler && t != nil && t.String() == "net/url.Values" {
				w.query(w.constStr(n.Index, v), "string[]")
			}
		case *ast.Ident:
			if code := w.errs[w.info.Uses[n]]; code != "" {
				w.addErr(statusOf(code), code)
			}
		}
		return true
	})
}

func (w *walker) addErr(status int, code string) {
	if code != "" && status > 0 && !slices.Contains(w.ep.Errors, APIError{status, code}) {
		w.ep.Errors = append(w.ep.Errors, APIError{status, code})
	}
}

// statusOf: padanan status HTTP dengan fungsi fail/mapErr/ErrStatus tiap paket. 0 = tidak pernah sampai ke klien.
func statusOf(code string) int {
	switch code {
	case "invalid_input", "invalid_token":
		return 400
	case "invalid_credentials", "mfa_invalid":
		return 401
	case "forbidden", "email_not_verified", "COMPANY_SUSPENDED", "owner_protected":
		return 403
	case "not_found":
		return 404
	case "conflict", "no_company", "limit_reached", "last_login_method", "identity_taken", "issuer_mismatch", "account_disabled", "FX_PROVIDER_NOT_CONFIGURED":
		return 409
	case "role_not_found":
		return 422
	}
	if code == strings.ToUpper(code) {
		return 422
	}
	return 0
}

func (w *walker) call(c *ast.CallExpr, v env) bool {
	o := w.funcOf(c.Fun)
	if o == nil {
		if id, ok := c.Fun.(*ast.Ident); ok && w.handler {
			if l := w.lits[w.info.Uses[id]]; l != nil {
				w.walk(l.Body, w.bind(l.Type, c, v))
			}
		}
		return true
	}
	name, full := o.Name(), o.FullName()
	switch {
	case full == "(*siak/internal/company.Service).Do":
		w.perm(c.Args[2], c.Args[3], v)
		for _, code := range []string{"forbidden", "COMPANY_SUSPENDED", "no_company"} {
			w.addErr(statusOf(code), code)
		}
		w.walk(c.Args[4], v)
		return false
	case full == "(*net/http.Request).Cookie" || full == "net/http.SetCookie":
		return true
	case full == "(net/url.Values).Get" && w.handler:
		w.query(w.constStr(c.Args[0], v), "string")
		return true
	case full == "github.com/google/uuid.Parse" || full == "strconv.Atoi" || full == "strconv.ParseInt":
		if q, ok := c.Args[0].(*ast.CallExpr); ok && w.handler {
			if f := w.funcOf(q.Fun); f != nil && f.FullName() == "(net/url.Values).Get" {
				w.query(w.constStr(q.Args[0], v), map[bool]string{true: "uuid", false: "integer"}[name == "Parse"])
				return false
			}
		}
		return true
	case full == "(*encoding/json.Decoder).Decode" && w.handler:
		e, _ := w.resolve(c.Args[0], v)
		if u, ok := e.(*ast.UnaryExpr); ok {
			w.setBody(w.info.TypeOf(u.X))
		}
		return true
	case full == "(net/http.ResponseWriter).WriteHeader" && w.handler:
		for _, code := range w.codes(c.Args[0], v) {
			w.respond(code, nil, v)
		}
		return false
	case full == "net/http.Redirect" && w.handler:
		for _, code := range w.codes(c.Args[3], v) {
			w.respond(code, nil, v)
		}
		return true
	case slices.Contains([]string{"write", "writeJSON"}, name) && w.handler:
		codes := w.codes(c.Args[1], v)
		for _, code := range codes {
			w.respond(code, c.Args[2], v)
		}
		w.walk(c.Args[1], v)
		w.walk(c.Args[2], v)
		return false
	case slices.Contains(errHelpers, name):
		if name == "Is" || name == "As" {
			return false // errors.Is(err, ErrX) = pemeriksaan, bukan galat yang dilempar
		}
		for i, a := range c.Args { // fail(w, http.StatusConflict, "kode")
			if code := w.constStr(a, v); code != "" && i > 0 {
				for _, st := range w.codes(c.Args[i-1], v) {
					w.addErr(st, code)
				}
			}
		}
		return name == "fail" || name == "mapErr"
	}
	f := w.fns[o.Origin()]
	if f == nil {
		return true
	}
	nv := w.bind(f.typ, c, v)
	was := w.handler
	sig := o.Type().(*types.Signature)
	http := false
	for i := range sig.Params().Len() {
		t := sig.Params().At(i).Type().String()
		http = http || t == "net/http.ResponseWriter" || t == "*net/http.Request"
	}
	w.handler = was && (http || f.typ.Results != nil && strings.Contains(types.ExprString(f.typ.Results.List[0].Type), "http.HandlerFunc"))
	before := len(w.ep.Query)
	w.walk(f.body, nv)
	if w.handler && len(w.ep.Query) > before && sig.Results().Len() == 1 && sig.Results().At(0).Type().String() == "int" {
		w.ep.Query[before].Type = "integer" // qInt(r, "year")
	}
	w.handler = was
	return true
}

// bind mengikat argumen pemanggilan ke nama parameternya.
func (w *walker) bind(t *ast.FuncType, c *ast.CallExpr, v env) env {
	nv, i := env{}, 0
	for _, p := range t.Params.List {
		for _, id := range p.Names {
			if i < len(c.Args) {
				nv[w.info.Defs[id]] = bound{c.Args[i], v}
			}
			i++
		}
	}
	return nv
}

func (w *walker) perm(mod, act ast.Expr, v env) {
	action := w.constStr(act, v)
	m := w.constStr(mod, v)
	if m == "" || action == "" {
		// modul/aksi ditentukan isi data (mis. jenis mitra): kumpulkan konstanta yang pernah diisikan
		e, _ := w.resolve(mod, v)
		a, _ := w.resolve(act, v)
		ms, as := w.consts(e, m), w.consts(a, action)
		if slices.Equal(as, []string{"create", "edit"}) { // satu handler untuk buat (POST) dan ubah (PUT)
			as = map[bool][]string{true: {"edit"}, false: {"create"}}[w.ep.Method == "PUT"]
		}
		for _, a := range as {
			alt := []string{}
			for _, m := range ms {
				alt = append(alt, w.permKey(m, a))
			}
			w.addPerm(strings.Join(alt, "|")) // salah satu, tergantung isi data
		}
		return
	}
	w.addPerm(w.permKey(m, action))
}

func (w *walker) permKey(m, action string) string {
	if c := rbac.Candidates(m, w.ep.Path); len(c) == 2 {
		m = c[1]
	}
	return m + ":" + action
}

func (w *walker) addPerm(p string) {
	if !slices.Contains(w.ep.Perms, p) {
		w.ep.Perms = append(w.ep.Perms, p)
	}
}

// consts: semua konstanta string yang dapat bernilai e (variabel lokal, hasil fungsi pembantu).
func (w *walker) consts(e ast.Expr, known string) (out []string) {
	if known != "" {
		return []string{known}
	}
	add := func(x ast.Expr) {
		if s := w.str(x); s != "" && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	returns := func(x ast.Expr, i int) {
		if c, ok := x.(*ast.CallExpr); ok {
			if f := w.callee(c.Fun); f != nil {
				ast.Inspect(f.body, func(n ast.Node) bool {
					if r, ok := n.(*ast.ReturnStmt); ok && i < len(r.Results) {
						add(r.Results[i])
					}
					return true
				})
			}
		}
	}
	returns(e, 0)
	if id, ok := e.(*ast.Ident); ok {
		obj := w.info.ObjectOf(id)
		for _, f := range w.fns {
			if f.body.Pos() <= obj.Pos() && obj.Pos() <= f.body.End() {
				ast.Inspect(f.body, func(n ast.Node) bool {
					if a, ok := n.(*ast.AssignStmt); ok {
						for i, l := range a.Lhs {
							if li, ok := l.(*ast.Ident); ok && w.info.ObjectOf(li) == obj {
								if len(a.Rhs) == len(a.Lhs) {
									add(a.Rhs[i])
									returns(a.Rhs[i], 0)
								} else {
									returns(a.Rhs[0], i)
								}
							}
						}
					}
					return true
				})
			}
		}
	}
	if len(out) == 0 {
		out = []string{"?"}
	}
	slices.Sort(out)
	return
}

func (w *walker) codes(e ast.Expr, v env) (out []int) {
	e, _ = w.resolve(e, v)
	if c := w.info.Types[e].Value; c != nil && c.Kind() == constant.Int {
		n, _ := constant.Int64Val(c)
		return []int{int(n)}
	}
	if id, ok := e.(*ast.Ident); ok { // code := 200; if created { code = 201 }
		obj := w.info.ObjectOf(id)
		for n := range w.seen {
			ast.Inspect(n, func(n ast.Node) bool {
				if a, ok := n.(*ast.AssignStmt); ok && len(a.Lhs) == len(a.Rhs) {
					for i, l := range a.Lhs {
						if li, ok := l.(*ast.Ident); ok && w.info.ObjectOf(li) == obj {
							if c := w.info.Types[a.Rhs[i]].Value; c != nil {
								k, _ := constant.Int64Val(c)
								if !slices.Contains(out, int(k)) {
									out = append(out, int(k))
								}
							}
						}
					}
				}
				return true
			})
		}
	}
	return
}

func (w *walker) query(name, typ string) {
	if name == "" {
		return
	}
	for i, q := range w.ep.Query {
		if q.Name == name {
			if q.Type == "string" {
				w.ep.Query[i].Type = typ
			}
			return
		}
	}
	w.ep.Query = append(w.ep.Query, Field{Name: name, Type: byName(name, typ)})
}

func (w *walker) setBody(t types.Type) {
	if t == nil || w.ep.Body != "" || w.ep.Fields != nil {
		return
	}
	if n, ok := types.Unalias(t).(*types.Named); ok {
		w.ep.Body = w.typeName(n)
	} else if s, ok := t.Underlying().(*types.Struct); ok {
		w.ep.Fields = w.fields(s)
	}
}

func (w *walker) respond(status int, e ast.Expr, v env) {
	r := Response{Status: status}
	if e != nil {
		e, v = w.resolve(e, v)
		if m, ok := e.(*ast.CompositeLit); ok {
			if _, isMap := w.info.TypeOf(m).Underlying().(*types.Map); isMap {
				for _, el := range m.Elts {
					kv := el.(*ast.KeyValueExpr)
					name := w.constStr(kv.Key, v)
					if name == "error" {
						w.addErr(status, w.constStr(kv.Value, v))
						if len(m.Elts) == 1 {
							return
						}
					}
					val, _ := w.resolve(kv.Value, v)
					r.Fields = append(r.Fields, Field{Name: name, Type: w.typ(w.info.TypeOf(val))})
				}
			}
		}
		if r.Fields == nil {
			r.Type = w.typ(w.info.TypeOf(e))
		}
	}
	if status >= 400 && r.Fields == nil {
		return
	}
	for _, x := range w.ep.Responses {
		if reflect.DeepEqual(x, r) {
			return
		}
	}
	w.ep.Responses = append(w.ep.Responses, r)
}

// byName: string yang menurut konvensi nama selalu berisi UUID, tanggal YYYY-MM-DD, atau masa YYYY-MM.
func byName(name, typ string) string {
	switch {
	case typ != "string":
	case strings.HasSuffix(name, "_id") && name != "key_id", name == "asset":
		return "uuid"
	case slices.Contains([]string{"date", "from", "to", "as_of", "week_start"}, name), strings.HasSuffix(name, "_date"):
		return "date"
	case name == "period", name == "through":
		return "month"
	}
	return typ
}

func (g *gen) typ(t types.Type) string {
	t = types.Unalias(t)
	switch x := t.(type) {
	case *types.Pointer:
		return g.typ(x.Elem())
	case *types.Named:
		switch x.Obj().Pkg().Path() + "." + x.Obj().Name() {
		case "github.com/google/uuid.UUID":
			return "uuid"
		case "time.Time":
			return "datetime"
		case "siak/internal/ledger.Money":
			return "money"
		case "encoding/json.RawMessage":
			return "object"
		}
		if _, ok := x.Underlying().(*types.Struct); ok {
			return g.typeName(x)
		}
		return g.typ(x.Underlying())
	case *types.Slice:
		if b, ok := x.Elem().(*types.Basic); ok && b.Kind() == types.Byte {
			return "string"
		}
		return g.typ(x.Elem()) + "[]"
	case *types.Array:
		return g.typ(x.Elem()) + "[]"
	case *types.Map:
		return "map:" + g.typ(x.Elem())
	case *types.Basic:
		switch {
		case x.Info()&types.IsBoolean != 0:
			return "boolean"
		case x.Info()&types.IsInteger != 0:
			return "integer"
		case x.Info()&types.IsFloat != 0:
			return "number"
		case x.Info()&types.IsString != 0:
			return "string"
		}
	case *types.Struct:
		return "object"
	}
	return "any"
}

func (g *gen) typeName(n *types.Named) string {
	name := n.Obj().Name()
	if prev := g.names[name]; prev != nil && prev.Obj() != n.Obj() {
		name = n.Obj().Pkg().Name() + "." + name // nama sama di paket lain
	}
	if g.names[name] == nil {
		g.names[name] = n
		g.types[name] = g.fields(n.Underlying().(*types.Struct))
	}
	return "{" + name + "}"
}

func (g *gen) fields(s *types.Struct) []Field {
	out := []Field{}
	for i := range s.NumFields() {
		f := s.Field(i)
		name, opts, _ := strings.Cut(reflect.StructTag(s.Tag(i)).Get("json"), ",")
		if !f.Exported() && !f.Embedded() || name == "-" {
			continue
		}
		if f.Embedded() && name == "" {
			t := f.Type()
			if p, ok := t.(*types.Pointer); ok {
				t = p.Elem()
			}
			if st, ok := t.Underlying().(*types.Struct); ok {
				out = append(out, g.fields(st)...)
				continue
			}
		}
		if name == "" {
			name = strings.ToLower(f.Name())
		}
		_, ptr := f.Type().(*types.Pointer)
		out = append(out, Field{Name: name, Type: byName(name, g.typ(f.Type())), Opt: ptr || strings.Contains(opts, "omitempty"), Note: g.notes[f.Pos()]})
	}
	return out
}
