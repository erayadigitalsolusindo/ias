package ledger

import (
	"context"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W35: penyusutan fiskal. Hanya hitungan laporan (tidak ada jurnal): bulanan sejak bulan mulai dipakai, nilai sisa 0, umur = tahun kelompok × 12.
// Tarif kelompok tidak ditanam di kode — diimpor perusahaan dari lampiran resmi dengan sumbernya (PRD Pajak FR-TX-500).

var ErrFiscalGroup = errors.New("FISCAL_GROUP_INVALID")

type FiscalGroup struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	LifeYears int    `json:"life_years"`
	DBRateBP  *int   `json:"db_rate_bp"` // tarif saldo menurun tahunan; nil = hanya garis lurus
}

type FiscalGroupRow struct {
	Code      string `json:"code"`
	Name      string `json:"name"`
	LifeYears int    `json:"life_years"`
	DBRate    string `json:"db_rate"` // persen, kosong = hanya garis lurus
}

type FiscalGroups struct {
	Source string        `json:"source"`
	Groups []FiscalGroup `json:"groups"`
}

type FiscalRow struct {
	AssetID    uuid.UUID `json:"asset_id"`
	Number     string    `json:"number"`
	Name       string    `json:"name"`
	Group      string    `json:"group"`
	Method     string    `json:"method"`
	Commercial Money     `json:"commercial"` // beban penyusutan komersial tahun itu
	Fiscal     Money     `json:"fiscal"`
	Diff       Money     `json:"diff"` // fiskal − komersial; positif = koreksi fiskal negatif
	CommAccum  Money     `json:"comm_accum"`
	FiscAccum  Money     `json:"fisc_accum"`
	TempDiff   Money     `json:"temp_diff"` // nilai buku komersial − nilai buku fiskal pada akhir tahun
}

type FiscalReport struct {
	Year       int         `json:"year"`
	Source     string      `json:"source"`
	Rows       []FiscalRow `json:"rows"`
	Unmapped   int         `json:"unmapped"` // aset tanpa kelompok fiskal atau kelompoknya tidak ada lagi
	Commercial Money       `json:"commercial"`
	Fiscal     Money       `json:"fiscal"`
	Diff       Money       `json:"diff"`
}

// yearTotals: jumlah tahun `year` dan akumulasi sampai akhir tahun itu dari rencana bulanan (indeks 0 = bulan idx start; berhenti sebelum idx end).
func yearTotals(plan []Money, start, end, year int) (amt, accum Money) {
	for k, v := range plan {
		if start+k >= end {
			break
		}
		if y := (start + k) / 12; y == year {
			amt += v
			accum += v
		} else if y < year {
			accum += v
		}
	}
	return
}

func (s *Service) FiscalGroups(ctx context.Context, cl auth.Claims) (out FiscalGroups, err error) {
	out.Groups = []FiscalGroup{}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out.Groups, out.Source, err = loadFiscalGroups(ctx, tx)
		return err
	})
	return
}

func loadFiscalGroups(ctx context.Context, tx pgx.Tx) ([]FiscalGroup, string, error) {
	var src string
	if err := tx.QueryRow(ctx, `SELECT COALESCE((SELECT source FROM asset_fiscal_source), '')`).Scan(&src); err != nil {
		return nil, "", err
	}
	rows, err := tx.Query(ctx, `SELECT code, name, life_years, db_rate_bp FROM asset_fiscal_groups ORDER BY code`)
	if err != nil {
		return nil, "", err
	}
	g, err := pgx.CollectRows(rows, pgx.RowToStructByPos[FiscalGroup])
	if g == nil {
		g = []FiscalGroup{}
	}
	return g, src, err
}

// ImportFiscalGroups mengganti seluruh tabel kelompok. Sumber (mis. "PMK 72/2023 Lampiran, dicek <tanggal>") wajib.
func (s *Service) ImportFiscalGroups(ctx context.Context, cl auth.Claims, source string, rows []FiscalGroupRow) error {
	source = strings.TrimSpace(source)
	if source == "" || len(source) > 300 || len(rows) == 0 || len(rows) > 100 {
		return ErrInvalid
	}
	list := make([]FiscalGroup, 0, len(rows))
	seen := map[string]bool{}
	for _, r := range rows {
		g := FiscalGroup{Code: strings.ToUpper(strings.TrimSpace(r.Code)), Name: strings.TrimSpace(r.Name), LifeYears: r.LifeYears}
		if g.Code == "" || len(g.Code) > 20 || len(g.Name) > 100 || seen[g.Code] || g.LifeYears < 1 || g.LifeYears > 100 {
			return ErrInvalid
		}
		seen[g.Code] = true
		if t := strings.TrimSpace(r.DBRate); t != "" {
			p, err := strconv.ParseFloat(t, 64)
			if err != nil || p <= 0 || p > 100 {
				return ErrInvalid
			}
			bp := int(math.Round(p * 100))
			g.DBRateBP = &bp
		}
		list = append(list, g)
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM asset_fiscal_groups`); err != nil {
			return err
		}
		for _, g := range list {
			if _, err := tx.Exec(ctx, `INSERT INTO asset_fiscal_groups (company_id, code, name, life_years, db_rate_bp) VALUES ($1,$2,$3,$4,$5)`,
				cl.Company, g.Code, g.Name, g.LifeYears, g.DBRateBP); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO asset_fiscal_source (company_id, source) VALUES ($1,$2)
			ON CONFLICT (company_id) DO UPDATE SET source=$2, updated_at=now()`, cl.Company, source); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.fiscal_import", "asset_fiscal_groups", cl.Company.String(), map[string]any{"rows": len(list)})
	})
}

// SetAssetFiscal menetapkan kelompok + metode fiskal satu aset; group kosong = lepas. Tidak berefek ke buku besar, jadi boleh kapan saja.
func (s *Service) SetAssetFiscal(ctx context.Context, cl auth.Claims, id uuid.UUID, group, method string) error {
	group = strings.ToUpper(strings.TrimSpace(group))
	if group != "" && method != "straight_line" && method != "declining_balance" {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		if _, err := lockAsset(ctx, tx, id); err != nil {
			return err
		}
		var g, m any
		if group != "" {
			var rate *int
			if err := tx.QueryRow(ctx, `SELECT db_rate_bp FROM asset_fiscal_groups WHERE code=$1`, group).Scan(&rate); errors.Is(err, pgx.ErrNoRows) {
				return ErrFiscalGroup
			} else if err != nil {
				return err
			}
			if method == "declining_balance" && rate == nil {
				return ErrFiscalGroup // kelompok hanya garis lurus
			}
			g, m = group, method
		}
		if _, err := tx.Exec(ctx, `UPDATE fixed_assets SET fiscal_group=$2, fiscal_method=$3 WHERE id=$1`, id, g, m); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "asset.fiscal_set", "fixed_asset", id.String(), map[string]any{"group": group})
	})
}

// FiscalReport membandingkan penyusutan komersial dan fiskal satu tahun (bahan koreksi fiskal / lampiran SPT Badan).
func (s *Service) FiscalReport(ctx context.Context, cl auth.Claims, year int) (out FiscalReport, err error) {
	if year < 2000 || year > 2100 {
		return out, ErrInvalid
	}
	out = FiscalReport{Year: year, Rows: []FiscalRow{}}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		groups, src, err := loadFiscalGroups(ctx, tx)
		if err != nil {
			return err
		}
		out.Source = src
		byCode := map[string]FiscalGroup{}
		for _, g := range groups {
			byCode[g.Code] = g
		}
		list, err := loadAssets(ctx, tx, "9999-12", `WHERE a.acquired_on <= make_date($2,12,31) AND (a.disposed_on IS NULL OR a.disposed_on >= make_date($2,1,1))`, year)
		if err != nil {
			return err
		}
		for _, a := range list {
			g, ok := byCode[a.FiscalGroup]
			if !ok {
				out.Unmapped++
				continue
			}
			svc, _ := parseDate(a.InServiceOn)
			start := monthIdx(svc)
			cEnd, fEnd := start+a.LifeMonths, start+g.LifeYears*12
			if a.DisposedOn != nil {
				dd, _ := parseDate(*a.DisposedOn)
				cEnd, fEnd = min(cEnd, monthIdx(dd)), min(fEnd, monthIdx(dd))
			}
			cAmt, cAcc := yearTotals(deprSchedule(a.Cost, a.Salvage, a.LifeMonths, a.Method, a.RateBP), start, cEnd, year)
			rate := 0
			if a.FiscalMethod == "declining_balance" && g.DBRateBP != nil {
				rate = *g.DBRateBP
			}
			method := "straight_line"
			if rate > 0 {
				method = "declining_balance"
			}
			fAmt, fAcc := yearTotals(deprSchedule(a.Cost, 0, g.LifeYears*12, method, rate), start, fEnd, year)
			r := FiscalRow{AssetID: a.ID, Number: a.Number, Name: a.Name, Group: g.Code, Method: method, Commercial: cAmt, Fiscal: fAmt,
				Diff: fAmt - cAmt, CommAccum: cAcc, FiscAccum: fAcc, TempDiff: fAcc - cAcc}
			out.Rows = append(out.Rows, r)
			out.Commercial += cAmt
			out.Fiscal += fAmt
		}
		out.Diff = out.Fiscal - out.Commercial
		return nil
	})
	return
}
