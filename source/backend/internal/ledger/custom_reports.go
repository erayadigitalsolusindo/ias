package ledger

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W36: laporan kustom (FR-RP-03): pilih rentang, kelas akun, pusat biaya, pengelompokan dan kolom, lalu simpan.
// Mengukur mutasi jurnal posted (tanpa jurnal penutup). net = kredit − debit, seperti laba rugi.

type ReportConfig struct {
	From         string     `json:"from"`
	To           string     `json:"to"`
	Classes      []string   `json:"classes"`  // kosong = semua kelas
	GroupBy      string     `json:"group_by"` // account | class | month | cost_center
	CostCenterID *uuid.UUID `json:"cost_center_id"`
	Columns      []string   `json:"columns"` // subset debit, credit, net (kosong = semuanya); hanya pengaturan tampilan
}

type ReportRow struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Debit  Money  `json:"debit"`
	Credit Money  `json:"credit"`
	Net    Money  `json:"net"`
}

type ReportResult struct {
	Config      ReportConfig `json:"config"`
	Rows        []ReportRow  `json:"rows"`
	TotalDebit  Money        `json:"total_debit"`
	TotalCredit Money        `json:"total_credit"`
	TotalNet    Money        `json:"total_net"`
}

type SavedReport struct {
	ID     uuid.UUID    `json:"id"`
	Name   string       `json:"name"`
	Config ReportConfig `json:"config"`
}

var reportColumns = []string{"debit", "credit", "net"}

func (c *ReportConfig) normalize() error {
	if _, _, err := dateRange(c.From, c.To); err != nil {
		return err
	}
	for _, k := range c.Classes {
		if !validClass(k) {
			return ErrInvalid
		}
	}
	for _, k := range c.Columns {
		if !slices.Contains(reportColumns, k) {
			return ErrInvalid
		}
	}
	if !slices.Contains([]string{"account", "class", "month", "cost_center"}, c.GroupBy) {
		return ErrInvalid
	}
	return nil
}

// Ekspresi pengelompokan: konstanta di sini, tidak pernah dari input.
var reportGroups = map[string]struct{ key, label string }{
	"account":     {"a.code", "a.name"},
	"class":       {"a.class", "a.class"},
	"month":       {"to_char(j.journal_date,'YYYY-MM')", "to_char(j.journal_date,'YYYY-MM')"},
	"cost_center": {"COALESCE(c.code,'')", "COALESCE(c.name,'')"},
}

func runReport(ctx context.Context, tx pgx.Tx, cfg ReportConfig) (out ReportResult, err error) {
	f, t, _ := dateRange(cfg.From, cfg.To)
	g := reportGroups[cfg.GroupBy]
	out = ReportResult{Config: cfg, Rows: []ReportRow{}}
	classes := cfg.Classes
	if classes == nil {
		classes = []string{}
	}
	rows, err := tx.Query(ctx, `SELECT `+g.key+`, `+g.label+`, COALESCE(SUM((l.debit*100)::bigint),0)::bigint, COALESCE(SUM((l.credit*100)::bigint),0)::bigint
		FROM journal_lines l
		JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date BETWEEN $1 AND $2
			AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals x WHERE x.id = j.reverses_id AND x.kind = 'closing')
		JOIN gl_accounts a ON a.id = l.account_id
		LEFT JOIN cost_centers c ON c.id = l.cost_center_id
		WHERE (cardinality($3::text[]) = 0 OR a.class = ANY($3)) AND ($4::uuid IS NULL OR l.cost_center_id = $4)
		GROUP BY 1, 2 ORDER BY 1`, f, t, classes, cfg.CostCenterID)
	if err != nil {
		return
	}
	defer rows.Close()
	for rows.Next() {
		var r ReportRow
		var d, c int64
		if err = rows.Scan(&r.Key, &r.Label, &d, &c); err != nil {
			return
		}
		r.Debit, r.Credit, r.Net = Money(d), Money(c), Money(c-d)
		out.Rows = append(out.Rows, r)
		out.TotalDebit += r.Debit
		out.TotalCredit += r.Credit
		out.TotalNet += r.Net
	}
	return out, rows.Err()
}

// RunReport menjalankan konfigurasi apa adanya (pratinjau sebelum disimpan).
func (s *Service) RunReport(ctx context.Context, cl auth.Claims, cfg ReportConfig) (out ReportResult, err error) {
	if err = cfg.normalize(); err != nil {
		return
	}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) (err error) {
		out, err = runReport(ctx, tx, cfg)
		return
	})
	return
}

func (s *Service) SavedReports(ctx context.Context, cl auth.Claims) (out []SavedReport, err error) {
	out = []SavedReport{}
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, config FROM saved_reports ORDER BY name`)
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v SavedReport, err error) {
			var raw []byte
			if err = r.Scan(&v.ID, &v.Name, &raw); err == nil {
				err = json.Unmarshal(raw, &v.Config)
			}
			return
		})
		return err
	})
	if out == nil {
		out = []SavedReport{}
	}
	return
}

func (s *Service) SaveReport(ctx context.Context, cl auth.Claims, name string, cfg ReportConfig) (id uuid.UUID, err error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 100 {
		return uuid.Nil, ErrInvalid
	}
	if err = cfg.normalize(); err != nil {
		return
	}
	raw, _ := json.Marshal(cfg)
	id = uuid.New()
	err = s.co.Do(ctx, cl, "reports", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO saved_reports (id, company_id, name, config, created_by) VALUES ($1,$2,$3,$4,$5)
			ON CONFLICT (company_id, name) DO UPDATE SET config = EXCLUDED.config RETURNING id`, id, cl.Company, name, raw, cl.Account); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "report.save", "saved_report", name, nil)
	})
	return
}

func (s *Service) DeleteSavedReport(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "reports", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM saved_reports WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "report.delete", "saved_report", id.String(), nil)
	})
}

// RunSavedReport menjalankan laporan tersimpan; rentang tanggal dapat diganti per eksekusi (kosong = yang tersimpan).
func (s *Service) RunSavedReport(ctx context.Context, cl auth.Claims, id uuid.UUID, from, to string) (out ReportResult, err error) {
	err = s.co.Do(ctx, cl, "reports", "view", func(tx pgx.Tx) error {
		var raw []byte
		if err := tx.QueryRow(ctx, `SELECT config FROM saved_reports WHERE id=$1`, id).Scan(&raw); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		var cfg ReportConfig
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return err
		}
		if from != "" {
			cfg.From = from
		}
		if to != "" {
			cfg.To = to
		}
		if err := cfg.normalize(); err != nil {
			return err
		}
		out, err = runReport(ctx, tx, cfg)
		return err
	})
	return
}
