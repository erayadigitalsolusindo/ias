package ledger

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// Danger Zone: pemilik perusahaan menghapus permanen data satu modul, termasuk jurnal yang sudah diposting.
// Pengecualian sadar atas "jurnal posted immutable" (lihat AGENTS.md); jejaknya tetap ada di log aktivitas.

type clearTable struct{ name, where string } // where kosong = semua baris perusahaan

type clearModule struct {
	key      string
	tables   []clearTable // urut hapus: perujuk lebih dulu
	journals string       // SQL id jurnal milik dokumen modul ini
	moves    []string     // stock_moves.source_type milik modul ini
	docs     []string     // jenis nomor dokumen yang kembali ke 1
	needs    []string     // modul yang harus kosong lebih dulu
	after    []string     // dijalankan setelah jurnal terhapus
}

const otherJournals = `*` // jurnal yang bukan milik dokumen modul mana pun

var journalTables = []clearTable{{"external_journals", ""}, {"bank_statements", ""}}

// Urut tampil. Semua tabel dan SQL di sini konstanta; RLS membatasi ke perusahaan aktif.
var clearModules = []clearModule{
	{key: "sales", tables: []clearTable{{"tax_return_notes", ""}, {"tax_coretax_results", "kind = 'faktur'"}, {"tax_out_invoices", ""}, {"tax_withholding_in", ""}, {"consign_settlements", ""},
		{"sales_allocations", ""}, {"sales_receipts", ""}, {"sales_invoices", ""}, {"sales_quotes", ""}},
		journals: `SELECT journal_id FROM sales_invoices UNION SELECT journal_id FROM sales_receipts UNION SELECT journal_id FROM sales_allocations UNION SELECT journal_id FROM consign_settlements`,
		moves:    []string{"invoice", "credit_note"}, docs: []string{"sales_quote", "sales_invoice", "sales_credit_note", "sales_receipt", "consign_payment", "tax_return"}},
	{key: "purchase", tables: []clearTable{{"tax_coretax_results", "kind = 'bupot'"}, {"tax_withholding_slips", ""}, {"tax_deposits", ""}, {"tax_in_invoices", ""},
		{"purchase_allocations", ""}, {"purchase_payments", ""}, {"purchase_expenses", ""}, {"purchase_bills", ""}, {"purchase_orders", ""}},
		journals: `SELECT journal_id FROM purchase_bills UNION SELECT journal_id FROM purchase_payments UNION SELECT journal_id FROM purchase_expenses UNION SELECT journal_id FROM purchase_allocations`,
		moves:    []string{"bill", "debit_note"}, docs: []string{"purchase_order", "purchase_invoice", "purchase_debit_note", "purchase_payment", "purchase_expense", "tax_withholding"}},
	{key: "inventory", tables: []clearTable{{"stock_docs", ""}}, journals: `SELECT journal_id FROM stock_docs`, moves: []string{"stock_doc"},
		docs: []string{"stock_adjustment", "stock_opname", "stock_transfer", "stock_assembly", "stock_consign_in", "stock_consign_return", "stock_owner_receipt"}},
	{key: "assets", tables: []clearTable{{"asset_depreciation", ""}, {"asset_depr_runs", ""}, {"fixed_assets", ""}, {"prepayments", ""}},
		journals: `SELECT journal_id FROM asset_depr_runs UNION SELECT acq_journal_id FROM fixed_assets UNION SELECT disposal_journal_id FROM fixed_assets UNION SELECT journal_id FROM prepayment_amort`,
		docs:     []string{"fixed_asset", "asset_disposal"}},
	{key: "payroll", tables: []clearTable{{"payroll_a1_slips", ""}, {"payroll_runs", ""}, {"payroll_honoraria", ""}, {"payroll_pph26", ""}},
		journals: `SELECT journal_id FROM payroll_runs UNION SELECT journal_id FROM payroll_honoraria UNION SELECT journal_id FROM payroll_pph26`, docs: []string{"tax_1721a1"}},
	{key: "equity", tables: []clearTable{{"equity_entries", ""}, {"financing_payments", ""}, {"financing_loans", ""}},
		journals: `SELECT journal_id FROM equity_entries UNION SELECT journal_id FROM financing_payments UNION SELECT disburse_journal_id FROM financing_loans`, docs: []string{"financing_loan"}},
	{key: "journal", tables: journalTables, journals: otherJournals},
	{key: "items", tables: []clearTable{{"item_bom", ""}, {"items", ""}, {"item_categories", ""}}, needs: []string{"sales", "purchase", "inventory"}},
	{key: "partners", tables: []clearTable{{"partners", ""}}, needs: []string{"sales", "purchase", "inventory"}},
	{key: "coa", tables: journalTables, journals: otherJournals, needs: []string{"sales", "purchase", "inventory", "assets", "payroll", "equity"}, after: []string{
		`DELETE FROM journal_templates`, `DELETE FROM budget_lines`, `DELETE FROM sales_settings`, `DELETE FROM purchase_settings`, `DELETE FROM asset_settings`, `DELETE FROM payroll_settings`,
		`UPDATE fx_settings SET gain_account_id = NULL, loss_account_id = NULL`, `UPDATE inventory_settings SET consign_account_id = NULL`,
		`UPDATE items SET inventory_account_id = NULL, cogs_account_id = NULL, revenue_account_id = NULL`,
		`DELETE FROM gl_accounts`, `UPDATE company_onboarding SET done_at = NULL WHERE step IN ('coa','bank')`}},
}

func findClear(key string) *clearModule {
	for i := range clearModules {
		if clearModules[i].key == key {
			return &clearModules[i]
		}
	}
	return nil
}

type ClearCount struct {
	Name  string `json:"name"` // nama tabel
	Count int64  `json:"count"`
}

type ClearStatus struct {
	Module string       `json:"module"`
	Counts []ClearCount `json:"counts"`
	// Penghalang: kunci modul yang harus dibersihkan dulu, atau period (periode tertutup), closing (tahun sudah ditutup), stock (stok jadi minus), locked (COA grup)
	BlockedBy []string `json:"blocked_by"`
	journals  []uuid.UUID
}

func countRows(ctx context.Context, tx pgx.Tx, t clearTable) (n int64, err error) {
	q := `SELECT count(*) FROM ` + t.name
	if t.where != "" {
		q += ` WHERE ` + t.where
	}
	err = tx.QueryRow(ctx, q).Scan(&n)
	return
}

func (m *clearModule) journalIDs(ctx context.Context, tx pgx.Tx) (ids []uuid.UUID, err error) {
	var q string
	switch m.journals {
	case "":
		return nil, nil
	case otherJournals:
		var own []string
		for _, o := range clearModules {
			if o.journals != "" && o.journals != otherJournals {
				own = append(own, o.journals)
			}
		}
		q = `WITH own(id) AS (` + strings.Join(own, " UNION ") + `) SELECT id FROM journals WHERE NOT EXISTS (SELECT 1 FROM own WHERE own.id = journals.id)`
	default: // berikut jurnal pembaliknya
		q = `WITH RECURSIVE d(id) AS (SELECT id FROM journals WHERE id IN (` + m.journals + `) UNION SELECT j.id FROM journals j JOIN d ON j.reverses_id = d.id) SELECT id FROM d`
	}
	rows, err := tx.Query(ctx, q)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

func (m *clearModule) status(ctx context.Context, tx pgx.Tx) (st ClearStatus, err error) {
	st = ClearStatus{Module: m.key, Counts: []ClearCount{}, BlockedBy: []string{}}
	add := func(name string, n int64) {
		if n > 0 {
			st.Counts = append(st.Counts, ClearCount{name, n})
		}
	}
	yes := func(q string, args ...any) (b bool, err error) { err = tx.QueryRow(ctx, q, args...).Scan(&b); return }
	block := func(why, q string, args ...any) error {
		b, err := yes(q, args...)
		if b {
			st.BlockedBy = append(st.BlockedBy, why)
		}
		return err
	}
	tables := m.tables
	if m.key == "coa" {
		tables = append([]clearTable{{"gl_accounts", ""}}, tables...)
	}
	for _, t := range tables {
		n, err := countRows(ctx, tx, t)
		if err != nil {
			return st, err
		}
		add(t.name, n)
	}
	if st.journals, err = m.journalIDs(ctx, tx); err != nil {
		return st, err
	}
	add("journals", int64(len(st.journals)))
	for _, k := range m.needs {
		for _, t := range findClear(k).tables {
			n, err := countRows(ctx, tx, t)
			if err != nil {
				return st, err
			}
			if n > 0 {
				st.BlockedBy = append(st.BlockedBy, k)
				break
			}
		}
	}
	switch m.key {
	case "coa":
		if err = block("items", `SELECT EXISTS (SELECT 1 FROM items WHERE track_stock)`); err != nil { // barang berstok wajib punya akun
			return
		}
		if err = block("locked", `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE locked)`); err != nil {
			return
		}
	case "purchase":
		if err = block("assets", `SELECT EXISTS (SELECT 1 FROM fixed_assets WHERE bill_id IS NOT NULL)`); err != nil {
			return
		}
	}
	if len(m.moves) > 0 {
		// Saldo tanpa mutasi modul ini harus tetap masuk akal: tidak minus (kecuali diizinkan) dan tidak menyisakan nilai tanpa qty.
		if err = block("stock", `SELECT EXISTS (SELECT 1 FROM stock_moves WHERE source_type = ANY($1)) AND (
			EXISTS (SELECT 1 FROM stock_moves WHERE source_type <> ALL($1) GROUP BY item_id, warehouse_id, consignor_id
				HAVING (sum(qty) < 0 OR sum(value) < 0) AND NOT COALESCE((SELECT allow_negative FROM inventory_settings), false) OR sum(qty) = 0 AND sum(value) <> 0)
			OR EXISTS (SELECT 1 FROM stock_moves WHERE source_type <> ALL($1) AND batch_no <> '' GROUP BY item_id, warehouse_id, batch_no HAVING sum(qty) < 0))`, m.moves); err != nil {
			return
		}
	}
	if err = block("period", `SELECT EXISTS (SELECT 1 FROM journals j JOIN accounting_periods p ON p.id = j.period_id WHERE j.id = ANY($1) AND p.status = 'closed')`, st.journals); err != nil {
		return
	}
	if m.journals != otherJournals && len(st.journals) > 0 { // jurnal penutup memuat laba dari dokumen yang akan hilang
		err = block("closing", `SELECT EXISTS (SELECT 1 FROM journals c WHERE c.kind = 'closing' AND c.status = 'posted' AND NOT EXISTS (SELECT 1 FROM journals r WHERE r.reverses_id = c.id AND r.status = 'posted'))`)
	}
	return
}

// ownerTx: hanya pemilik perusahaan; kunci API dan peran lain ditolak.
func (s *Service) ownerTx(ctx context.Context, cl auth.Claims, fn func(tx pgx.Tx) error) error {
	if cl.Scopes != "" {
		return ErrForbidden
	}
	return s.co.Do(ctx, cl, "company", "edit", func(tx pgx.Tx) error {
		var owner bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM company_members m JOIN roles r ON r.id = m.role_id WHERE m.company_id = $1 AND m.account_id = $2 AND r.key = 'owner')`, cl.Company, cl.Account).Scan(&owner); err != nil {
			return err
		}
		if !owner {
			return ErrForbidden
		}
		return fn(tx)
	})
}

func (s *Service) ClearPreview(ctx context.Context, cl auth.Claims) (out []ClearStatus, err error) {
	err = s.ownerTx(ctx, cl, func(tx pgx.Tx) error {
		for i := range clearModules {
			st, err := clearModules[i].status(ctx, tx)
			if err != nil {
				return err
			}
			out = append(out, st)
		}
		return nil
	})
	return
}

// ClearModule menghapus permanen data satu modul. confirmName harus sama dengan nama perusahaan.
func (s *Service) ClearModule(ctx context.Context, cl auth.Claims, key, confirmName string) error {
	m := findClear(key)
	if m == nil {
		return ErrNotFound
	}
	return s.ownerTx(ctx, cl, func(tx pgx.Tx) error {
		// FOR UPDATE menahan transaksi lain yang menyisipkan data perusahaan ini (pemeriksaan FK ke companies menunggu).
		var name string
		if err := tx.QueryRow(ctx, `SELECT name FROM companies WHERE id = $1 FOR UPDATE`, cl.Company).Scan(&name); err != nil {
			return err
		}
		if strings.TrimSpace(confirmName) != name {
			return ErrInvalid
		}
		st, err := m.status(ctx, tx)
		if err != nil {
			return err
		}
		if len(st.BlockedBy) > 0 {
			return ErrClearBlocked
		}
		for _, t := range m.tables {
			q := `DELETE FROM ` + t.name
			if t.where != "" {
				q += ` WHERE ` + t.where
			}
			if _, err := tx.Exec(ctx, q); err != nil {
				return err
			}
		}
		if len(st.journals) > 0 {
			if _, err := tx.Exec(ctx, `SELECT clear_journals($1)`, st.journals); err != nil {
				return err
			}
		}
		if len(m.moves) > 0 {
			if err := clearMoves(ctx, tx, cl.Company, m.moves); err != nil {
				return err
			}
		}
		for _, q := range m.after {
			if _, err := tx.Exec(ctx, q); err != nil {
				return err
			}
		}
		// Nomor mulai dari 1 lagi; awalan tetap. Nomor jurnal dipakai bersama, jadi hanya bila tak ada jurnal tersisa.
		if _, err := tx.Exec(ctx, `UPDATE doc_sequences SET last_no = 0 WHERE doc_type = ANY($1) OR doc_type = 'journal' AND NOT EXISTS (SELECT 1 FROM journals)`, m.docs); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "data.clear", "module", key, map[string]any{"counts": st.Counts})
	})
}

// clearMoves menghapus mutasi stok lalu menghitung ulang saldo, batch, dan lapisan FIFO dari mutasi yang tersisa.
// shortcut: lapisan FIFO tersisa digabung jadi satu lapisan per barang/gudang (nilai total tetap benar); putar ulang mutasi bila urutan biaya per lapisan dibutuhkan.
func clearMoves(ctx context.Context, tx pgx.Tx, company uuid.UUID, sources []string) error {
	var n int64
	if err := tx.QueryRow(ctx, `SELECT clear_stock_moves($1)`, sources).Scan(&n); err != nil || n == 0 {
		return err
	}
	for _, q := range []string{
		`DELETE FROM stock_balances WHERE company_id = $1`, `DELETE FROM stock_layers WHERE company_id = $1`, `DELETE FROM stock_batches WHERE company_id = $1`,
		`INSERT INTO stock_balances (company_id, item_id, warehouse_id, consignor_id, qty, value)
			SELECT $1, item_id, warehouse_id, consignor_id, sum(qty), sum(value) FROM stock_moves GROUP BY item_id, warehouse_id, consignor_id`,
		`INSERT INTO stock_layers (company_id, item_id, warehouse_id, consignor_id, qty, value)
			SELECT $1, item_id, warehouse_id, consignor_id, qty, value FROM stock_balances WHERE qty > 0 AND (SELECT valuation FROM inventory_settings) = 'fifo'`,
		`INSERT INTO stock_batches (company_id, item_id, warehouse_id, batch_no, expiry, qty)
			SELECT $1, item_id, warehouse_id, batch_no, max(expiry), sum(qty) FROM stock_moves WHERE batch_no <> '' GROUP BY item_id, warehouse_id, batch_no`,
	} {
		if _, err := tx.Exec(ctx, q, company); err != nil {
			return err
		}
	}
	return nil
}
