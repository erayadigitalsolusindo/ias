package ledger

import (
	"context"
	"encoding/csv"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Impor master (W9): COA, saldo awal, pelanggan, pemasok.
// Pratinjau memvalidasi per baris; konfirmasi menulis SELURUH berkas dalam SATU transaksi
// lewat service yang sama dengan input manual (createAccountTx / saveOpeningTx / insertPartnerTx).
// Tidak ada penulisan separuh: satu baris gagal = tidak ada yang ditulis.

const (
	maxImportBytes = 512 << 10 // 512 KB
	maxImportRows  = 500
)

var (
	ErrImportTooLarge    = errors.New("IMPORT_TOO_LARGE")
	ErrImportTooManyRows = errors.New("IMPORT_TOO_MANY_ROWS")
	ErrImportEmpty       = errors.New("IMPORT_EMPTY")
	ErrImportHeader      = errors.New("IMPORT_HEADER")
	ErrImportInvalidRows = errors.New("IMPORT_INVALID_ROWS")
)

type ImportInput struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

type ImportRow struct {
	Line   int      `json:"line"`
	Values []string `json:"values"`
	Errors []string `json:"errors"`
}

type ImportPreview struct {
	Type     string      `json:"type"`
	Headers  []string    `json:"headers"`
	Rows     []ImportRow `json:"rows"`
	Total    int         `json:"total"`
	Valid    int         `json:"valid"`
	Invalid  int         `json:"invalid"`
	Balanced bool        `json:"balanced"`
	Debit    Money       `json:"debit"`
	Credit   Money       `json:"credit"`
}

type ImportIssue struct {
	Line int    `json:"line"`
	Code string `json:"code"`
}

type coaImportRow struct {
	line                      int
	code, name, class, parent string
	pl                        string
	group, cash, noncurrent   bool
}

type openingImportRow struct {
	line      int
	accountID uuid.UUID
	debit     Money
	credit    Money
}

type partnerImportRow struct {
	line int
	in   PartnerInput
}

type importPlan struct {
	preview     ImportPreview
	coa         []coaImportRow
	opening     []openingImportRow
	partners    []partnerImportRow
	openingDate string
}

func importScope(typ string) (module, action string, ok bool) {
	switch typ {
	case "coa":
		return "coa", "create", true
	case "opening":
		return "journal", "create", true
	case "customers":
		return "sales", "create", true
	case "suppliers":
		return "purchase", "create", true
	}
	return "", "", false
}

func partnerKindOf(typ string) string {
	if typ == "suppliers" {
		return "supplier"
	}
	return "customer"
}

// parseImportCSV accepts ";" or "," (Indonesian Excel often exports ";"), strips the BOM,
// ignores empty lines, and enforces the size and row limits.
func parseImportCSV(content string) ([]string, [][]string, error) {
	if len(content) > maxImportBytes {
		return nil, nil, ErrImportTooLarge
	}
	content = strings.TrimPrefix(content, "\ufeff")
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if strings.TrimSpace(content) == "" {
		return nil, nil, ErrImportEmpty
	}
	first, _, _ := strings.Cut(content, "\n")
	delim := ','
	if strings.Count(first, ";") > strings.Count(first, ",") {
		delim = ';'
	}
	r := csv.NewReader(strings.NewReader(content))
	r.Comma = delim
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	raw, err := r.ReadAll()
	if err != nil {
		return nil, nil, ErrImportHeader
	}
	start := 0
	for start < len(raw) && strings.TrimSpace(strings.Join(raw[start], "")) == "" {
		start++
	}
	if start >= len(raw) {
		return nil, nil, ErrImportEmpty
	}
	var headers []string
	for _, h := range raw[start] {
		headers = append(headers, strings.ToLower(strings.TrimSpace(h)))
	}
	var rows [][]string
	for _, row := range raw[start+1:] {
		empty := true
		for i := range row {
			row[i] = strings.TrimSpace(row[i])
			if row[i] != "" {
				empty = false
			}
		}
		if !empty {
			rows = append(rows, row)
		}
	}
	if len(rows) == 0 {
		return nil, nil, ErrImportEmpty
	}
	if len(rows) > maxImportRows {
		return nil, nil, ErrImportTooManyRows
	}
	return headers, rows, nil
}

func columnIndex(headers []string, names ...string) (int, bool) {
	for _, want := range names {
		for i, h := range headers {
			if h == want {
				return i, true
			}
		}
	}
	return 0, false
}

func needHeaders(headers []string, names ...string) error {
	for _, n := range names {
		if _, ok := columnIndex(headers, n); !ok {
			return ErrImportHeader
		}
	}
	return nil
}

func cell(row []string, i int) string {
	if i < 0 || i >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[i])
}

func addIssue(row *ImportRow, code string) {
	for _, e := range row.Errors {
		if e == code {
			return
		}
	}
	row.Errors = append(row.Errors, code)
}

func parseImportBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "0", "false", "tidak", "no", "n":
		return false, nil
	case "1", "true", "ya", "yes", "y":
		return true, nil
	}
	return false, ErrInvalid
}

var importThousand = strings.NewReplacer("Rp", "", "rp", "", " ", "", "\u00a0", "")

// parseImportMoney reads Indonesian amounts. With a comma, "." is the thousands separator and "," the
// decimal one ("1.500.000,50"). Without a comma, a dot grouping three digits is also thousands
// ("1.500"), while "1500000.50" is read as a decimal. Negative and exponent forms are rejected.
func parseImportMoney(s string) (Money, error) {
	s = importThousand.Replace(strings.TrimSpace(s))
	if s == "" {
		return 0, nil
	}
	if strings.ContainsAny(s, "-+eE") {
		return 0, ErrInvalid
	}
	if strings.Contains(s, ",") {
		s = strings.ReplaceAll(s, ".", "")
	} else if n := strings.Count(s, "."); n > 1 || n == 1 && len(s)-strings.LastIndex(s, ".")-1 == 3 {
		s = strings.ReplaceAll(s, ".", "")
	}
	whole, frac, has := strings.Cut(s, ",")
	if !has {
		whole, frac, _ = strings.Cut(s, ".")
		if !strings.Contains(s, ".") {
			frac = ""
		}
	}
	if whole == "" {
		whole = "0"
	}
	switch len(frac) {
	case 0:
		frac = "00"
	case 1:
		frac += "0"
	case 2:
	default:
		return 0, ErrInvalid
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 {
		return 0, ErrInvalid
	}
	f, err := strconv.Atoi(frac)
	if err != nil || f < 0 {
		return 0, ErrInvalid
	}
	m := Money(w*100 + int64(f))
	if m > maxMoney {
		return 0, ErrInvalid
	}
	return m, nil
}

// ---- Pratinjau ----

func buildPlan(ctx context.Context, tx pgx.Tx, typ, content string) (*importPlan, error) {
	headers, rows, err := parseImportCSV(content)
	if err != nil {
		return nil, err
	}
	p := &importPlan{preview: ImportPreview{Type: typ, Headers: headers, Rows: []ImportRow{}}}
	switch typ {
	case "coa":
		err = p.buildCOA(ctx, tx, headers, rows)
	case "opening":
		err = p.buildOpening(ctx, tx, headers, rows)
	case "customers", "suppliers":
		err = p.buildPartners(ctx, tx, typ, headers, rows)
	default:
		return nil, ErrInvalid
	}
	if err != nil {
		return nil, err
	}
	p.preview.Total = len(p.preview.Rows)
	for _, r := range p.preview.Rows {
		if len(r.Errors) == 0 {
			p.preview.Valid++
		}
	}
	p.preview.Invalid = p.preview.Total - p.preview.Valid
	return p, nil
}

func (p *importPlan) buildCOA(ctx context.Context, tx pgx.Tx, headers []string, rows [][]string) error {
	if err := needHeaders(headers, "code", "name", "class", "parent_code", "is_group", "is_cash_bank"); err != nil {
		return err
	}
	ci, _ := columnIndex(headers, "code")
	ni, _ := columnIndex(headers, "name")
	li, _ := columnIndex(headers, "class")
	pli, hasPL := columnIndex(headers, "pl_section") // opsional
	nci, hasNC := columnIndex(headers, "noncurrent") // opsional: aset tidak lancar / kewajiban jangka panjang
	pi, _ := columnIndex(headers, "parent_code")
	gi, _ := columnIndex(headers, "is_group")
	bi, _ := columnIndex(headers, "is_cash_bank")

	type acct struct {
		group bool
		class string
	}
	existing := map[string]acct{}
	qrows, err := tx.Query(ctx, `SELECT code, is_group, class FROM gl_accounts`)
	if err != nil {
		return err
	}
	for qrows.Next() {
		var code, class string
		var group bool
		if err := qrows.Scan(&code, &group, &class); err != nil {
			qrows.Close()
			return err
		}
		existing[code] = acct{group, class}
	}
	qrows.Close()
	if err := qrows.Err(); err != nil {
		return err
	}

	seen := map[string]bool{}
	for i, r := range rows {
		row := ImportRow{Line: i + 2, Values: r, Errors: []string{}}
		code, name := cell(r, ci), cell(r, ni)
		class := strings.ToLower(cell(r, li))
		parent := cell(r, pi)
		group, gerr := parseImportBool(cell(r, gi))
		cash, cerr := parseImportBool(cell(r, bi))
		switch {
		case code == "" || len(code) > 20:
			addIssue(&row, "IMPORT_CODE")
		case seen[code] || existing[code].class != "":
			addIssue(&row, "IMPORT_DUP_CODE")
		}
		if name == "" || len(name) > 150 {
			addIssue(&row, "IMPORT_NAME")
		}
		pl := ""
		if hasPL {
			pl = strings.ToLower(cell(r, pli))
		}
		if _, ok := PLSection(class, pl); !validClass(class) || !ok {
			addIssue(&row, "IMPORT_CLASS")
		}
		noncurrent, nerr := false, error(nil)
		if hasNC {
			noncurrent, nerr = parseImportBool(cell(r, nci))
		}
		if noncurrent && class != "asset" && class != "liability" {
			addIssue(&row, "IMPORT_CLASS")
		}
		if gerr != nil || cerr != nil || nerr != nil {
			addIssue(&row, "IMPORT_BOOL")
		}
		if group && cash {
			addIssue(&row, "IMPORT_GROUP_CASH")
		}
		if cash && class != "asset" {
			addIssue(&row, "IMPORT_CLASS")
		}
		seen[code] = true
		p.coa = append(p.coa, coaImportRow{line: i + 2, code: code, name: name, class: class, parent: parent, pl: pl, group: group, cash: cash, noncurrent: noncurrent})
		p.preview.Rows = append(p.preview.Rows, row)
	}

	for i := range p.coa {
		par := p.coa[i].parent
		if par == "" {
			continue
		}
		row := &p.preview.Rows[i]
		if par == p.coa[i].code {
			addIssue(row, "IMPORT_PARENT_GROUP")
			continue
		}
		var group bool
		var class string
		found := false
		for j := range p.coa {
			if p.coa[j].code == par {
				group, class, found = p.coa[j].group, p.coa[j].class, true
				break
			}
		}
		if !found {
			if a, ok := existing[par]; ok {
				group, class, found = a.group, a.class, true
			}
		}
		switch {
		case !found:
			addIssue(row, "IMPORT_PARENT_MISSING")
		case !group:
			addIssue(row, "IMPORT_PARENT_GROUP")
		case class != p.coa[i].class:
			addIssue(row, "IMPORT_CLASS")
		}
	}
	return nil
}

func (p *importPlan) buildOpening(ctx context.Context, tx pgx.Tx, headers []string, rows [][]string) error {
	if err := needHeaders(headers, "account_code", "debit", "credit"); err != nil {
		return err
	}
	ai, _ := columnIndex(headers, "account_code")
	di, _ := columnIndex(headers, "debit")
	ci, _ := columnIndex(headers, "credit")

	type acct struct {
		id          uuid.UUID
		class       string
		group, live bool
	}
	accounts := map[string]acct{}
	qrows, err := tx.Query(ctx, `SELECT code, id, class, is_group, active FROM gl_accounts`)
	if err != nil {
		return err
	}
	for qrows.Next() {
		var code, class string
		var a acct
		if err := qrows.Scan(&code, &a.id, &class, &a.group, &a.live); err != nil {
			qrows.Close()
			return err
		}
		a.class = class
		accounts[code] = a
	}
	qrows.Close()
	if err := qrows.Err(); err != nil {
		return err
	}

	// Tanggal saldo awal = hari pertama tahun buku berjalan.
	var periodErr error
	err = tx.QueryRow(ctx, `SELECT to_char(start_date,'YYYY-MM-DD') FROM accounting_periods
		WHERE month_no = 1 AND fiscal_year = COALESCE((SELECT fiscal_year FROM accounting_periods
			WHERE current_date BETWEEN start_date AND end_date LIMIT 1), 0) LIMIT 1`).Scan(&p.openingDate)
	if errors.Is(err, pgx.ErrNoRows) {
		periodErr = errors.New("IMPORT_PERIOD")
	} else if err != nil {
		return err
	}

	var totalDebit, totalCredit Money
	for i, r := range rows {
		row := ImportRow{Line: i + 2, Values: r, Errors: []string{}}
		code := cell(r, ai)
		debit, derr := parseImportMoney(cell(r, di))
		credit, cerr := parseImportMoney(cell(r, ci))
		a, ok := accounts[code]
		switch {
		case !ok:
			addIssue(&row, "IMPORT_ACCOUNT")
		case a.group:
			addIssue(&row, "IMPORT_GROUP_ACCOUNT")
		case !a.live:
			addIssue(&row, "IMPORT_ACCOUNT")
		case !balanceSheet(a.class):
			addIssue(&row, "IMPORT_ACCOUNT")
		}
		if derr != nil || cerr != nil {
			addIssue(&row, "IMPORT_AMOUNT")
		} else if (debit > 0) == (credit > 0) {
			addIssue(&row, "IMPORT_SIDE")
		}
		if periodErr != nil {
			addIssue(&row, "IMPORT_PERIOD")
		}
		totalDebit, totalCredit = totalDebit+debit, totalCredit+credit
		p.opening = append(p.opening, openingImportRow{line: i + 2, accountID: a.id, debit: debit, credit: credit})
		p.preview.Rows = append(p.preview.Rows, row)
	}
	if totalDebit != totalCredit || len(rows) < 2 {
		for i := range p.preview.Rows {
			addIssue(&p.preview.Rows[i], "IMPORT_BALANCE")
		}
	}
	p.preview.Balanced = totalDebit == totalCredit && totalDebit > 0
	p.preview.Debit, p.preview.Credit = totalDebit, totalCredit
	return nil
}

func (p *importPlan) buildPartners(ctx context.Context, tx pgx.Tx, typ string, headers []string, rows [][]string) error {
	if err := needHeaders(headers, "code", "name", "npwp", "email", "phone", "address"); err != nil {
		return err
	}
	ci, _ := columnIndex(headers, "code")
	ni, _ := columnIndex(headers, "name")
	wi, _ := columnIndex(headers, "npwp")
	ei, _ := columnIndex(headers, "email")
	pi, _ := columnIndex(headers, "phone")
	ai, _ := columnIndex(headers, "address")
	kind := partnerKindOf(typ)

	existing := map[string]bool{}
	qrows, err := tx.Query(ctx, `SELECT code FROM partners WHERE kind = $1`, kind)
	if err != nil {
		return err
	}
	for qrows.Next() {
		var code string
		if err := qrows.Scan(&code); err != nil {
			qrows.Close()
			return err
		}
		existing[code] = true
	}
	qrows.Close()
	if err := qrows.Err(); err != nil {
		return err
	}

	seen := map[string]bool{}
	for i, r := range rows {
		row := ImportRow{Line: i + 2, Values: r, Errors: []string{}}
		in := PartnerInput{Kind: kind, Code: cell(r, ci), Name: cell(r, ni)}
		if v := cell(r, wi); v != "" {
			in.NPWP = &v
		}
		if v := cell(r, ei); v != "" {
			in.Email = &v
		}
		if v := cell(r, pi); v != "" {
			in.Phone = &v
		}
		if v := cell(r, ai); v != "" {
			in.Address = &v
		}
		switch {
		case in.Code == "" || len(in.Code) > 30:
			addIssue(&row, "IMPORT_CODE")
		case seen[in.Code] || existing[in.Code]:
			addIssue(&row, "IMPORT_DUP_CODE")
		}
		if in.Name == "" || len(in.Name) > 150 {
			addIssue(&row, "IMPORT_NAME")
		}
		if in.NPWP != nil && !npwpValid(*in.NPWP) {
			addIssue(&row, "IMPORT_NPWP")
		}
		if in.Email != nil && (!strings.Contains(*in.Email, "@") || len(*in.Email) > 254) {
			addIssue(&row, "IMPORT_EMAIL")
		}
		seen[in.Code] = true
		p.partners = append(p.partners, partnerImportRow{line: i + 2, in: in})
		p.preview.Rows = append(p.preview.Rows, row)
	}
	return nil
}

var nonDigits = regexp.MustCompile(`\D`)

func npwpValid(s string) bool {
	d := nonDigits.ReplaceAllString(s, "")
	return len(d) == 15 || len(d) == 16
}

// ---- Konfirmasi (satu transaksi) ----

func (s *Service) PreviewImport(ctx context.Context, cl auth.Claims, in ImportInput) (*ImportPreview, error) {
	module, action, ok := importScope(in.Type)
	if !ok {
		return nil, ErrInvalid
	}
	var out *ImportPreview
	err := s.co.Do(ctx, cl, module, action, func(tx pgx.Tx) error {
		p, err := buildPlan(ctx, tx, in.Type, in.Content)
		if err != nil {
			return err
		}
		out = &p.preview
		return nil
	})
	return out, err
}

// CommitImport writes every row in one transaction. Any invalid row means nothing is written;
// the caller receives the per-row issues to show.
func (s *Service) CommitImport(ctx context.Context, cl auth.Claims, in ImportInput) (created int, issues []ImportIssue, err error) {
	module, action, ok := importScope(in.Type)
	if !ok {
		return 0, nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, module, action, func(tx pgx.Tx) error {
		p, berr := buildPlan(ctx, tx, in.Type, in.Content)
		if berr != nil {
			return berr
		}
		if p.preview.Invalid > 0 {
			for _, r := range p.preview.Rows {
				if len(r.Errors) > 0 {
					issues = append(issues, ImportIssue{Line: r.Line, Code: r.Errors[0]})
				}
			}
			return ErrImportInvalidRows
		}
		var e error
		switch in.Type {
		case "coa":
			created, e = commitCOA(ctx, tx, cl, p.coa)
		case "opening":
			created, e = commitOpening(ctx, tx, cl, p)
		default:
			created, e = commitPartners(ctx, tx, cl, p.partners)
		}
		if e != nil {
			return e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "import."+in.Type, "import", in.Type, map[string]any{"rows": created})
	})
	if issues != nil {
		return 0, issues, err
	}
	return
}

func commitCOA(ctx context.Context, tx pgx.Tx, cl auth.Claims, rows []coaImportRow) (int, error) {
	ids := map[string]uuid.UUID{}
	qrows, err := tx.Query(ctx, `SELECT code, id FROM gl_accounts`)
	if err != nil {
		return 0, err
	}
	for qrows.Next() {
		var code string
		var id uuid.UUID
		if err := qrows.Scan(&code, &id); err != nil {
			qrows.Close()
			return 0, err
		}
		ids[code] = id
	}
	qrows.Close()
	if err := qrows.Err(); err != nil {
		return 0, err
	}
	pending := rows
	for len(pending) > 0 {
		var next []coaImportRow
		for _, r := range pending {
			var parent *uuid.UUID
			if r.parent != "" {
				id, ok := ids[r.parent]
				if !ok {
					next = append(next, r)
					continue
				}
				parent = &id
			}
			id := uuid.New()
			in := AccountInput{Code: r.code, Name: r.name, Class: r.class, PlSection: r.pl, ParentID: parent, IsGroup: r.group, IsCashBank: r.cash, Noncurrent: &r.noncurrent}
			if err := createAccountTx(ctx, tx, cl, id, in); err != nil {
				return 0, err
			}
			ids[r.code] = id
		}
		if len(next) == len(pending) {
			return 0, ErrImportHeader // induk melingkar; sudah ditolak di pratinjau
		}
		pending = next
	}
	return len(rows), nil
}

func commitOpening(ctx context.Context, tx pgx.Tx, cl auth.Claims, p *importPlan) (int, error) {
	lines := make([]Line, 0, len(p.opening))
	for _, r := range p.opening {
		lines = append(lines, Line{AccountID: r.accountID, Debit: r.debit, Credit: r.credit})
	}
	if _, err := saveOpeningTx(ctx, tx, cl, JournalInput{Date: p.openingDate, Memo: "Impor saldo awal", Lines: lines}); err != nil {
		return 0, err
	}
	return 1, nil
}

func commitPartners(ctx context.Context, tx pgx.Tx, cl auth.Claims, rows []partnerImportRow) (int, error) {
	for _, r := range rows {
		id, err := insertPartnerTx(ctx, tx, cl.Company, r.in)
		if err != nil {
			return 0, err
		}
		if err := activity.Log(ctx, tx, cl.Company, cl.Account, "partner.create", "partner", r.in.Code, map[string]any{"id": id, "kind": r.in.Kind}); err != nil {
			return 0, err
		}
	}
	return len(rows), nil
}

// ---- Templat ----

var importTemplates = map[string]string{
	"coa":       "code;name;class;parent_code;is_group;is_cash_bank;noncurrent;pl_section\r\n1100;Kas & Bank;asset;;1;0;0;\r\n1101;Kas Kecil;asset;1100;0;1;0;\r\n1601;Investasi Jangka Panjang;asset;;0;0;1;\r\n2101;Utang Usaha;liability;;0;0;0;\r\n3101;Modal Pemilik;equity;;0;0;0;\r\n4101;Penjualan;revenue;;0;0;0;revenue\r\n5101;Harga Pokok Penjualan;expense;;0;0;0;cogs\r\n5200;Beban Operasional;expense;;1;0;0;opex\r\n5201;Beban Gaji;expense;5200;0;0;0;opex",
	"opening":   "account_code;debit;credit\r\n1101;15000000;0\r\n3101;0;15000000",
	"customers": "code;name;npwp;email;phone;address\r\nC-001;Toko Sinar Jaya;123456789012345;sinar@example.com;0215550100;Jl. Merdeka 1, Jakarta",
	"suppliers": "code;name;npwp;email;phone;address\r\nS-001;CV Sumber Bahan;987654321012345;sumber@example.com;0215550200;Jl. Industri 8, Bekasi",
}

// ImportTemplate returns the CSV template (header + examples) with a BOM so Excel reads UTF-8.
func (s *Service) ImportTemplate(typ string) ([]byte, error) {
	body, ok := importTemplates[typ]
	if !ok {
		return nil, ErrInvalid
	}
	return append([]byte("\ufeff"), body...), nil
}
