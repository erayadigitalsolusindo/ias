package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// W29: PPh 21. Master karyawan pajak, tabel TER kategori A/B/C (diunggah operator dari
// lampiran resmi PMK 168/2023), dan perhitungan bulanan Januari–November memakai TER.
// Desember (perhitungan setahun) menyusul di W30. Perhitungan belum membuat jurnal.

// Kategori TER mengikuti status PTKP.
var terCategory = map[string]string{
	"TK/0": "A", "TK/1": "A", "K/0": "A",
	"TK/2": "B", "TK/3": "B", "K/1": "B", "K/2": "B",
	"K/3": "C",
}

type PayrollEmployee struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	NPWP       string    `json:"npwp"`
	NIK        string    `json:"nik"`
	PTKPStatus string    `json:"ptkp_status"`
	Category   string    `json:"ter_category"`
	DTP        bool      `json:"dtp"`
	Active     bool      `json:"active"`
}

type EmployeeInput struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	NPWP       string `json:"npwp"`
	NIK        string `json:"nik"`
	PTKPStatus string `json:"ptkp_status"`
	DTP        bool   `json:"dtp"`
	Active     bool   `json:"active"`
}

type TERBracket struct {
	ID       uuid.UUID `json:"id"`
	Category string    `json:"category"`
	Min      Money     `json:"min"`
	Max      *Money    `json:"max"`
	Rate     string    `json:"rate"`
}

type TERInput struct {
	Category string `json:"category"`
	Min      Money  `json:"min"`
	Max      *Money `json:"max"`
	Rate     string `json:"rate"`
}

type PayrollLineInput struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Gross      Money     `json:"gross"`
}

type PayrollLine struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	PTKPStatus string    `json:"ptkp_status"`
	Category   string    `json:"ter_category"`
	Gross      Money     `json:"gross"`
	Rate       string    `json:"rate"`
	PPH21      Money     `json:"pph21"`
	DTP        Money     `json:"dtp_amount"`
	// Hanya terisi pada perhitungan Desember (setahun).
	AnnualGross  Money `json:"annual_gross,omitempty"`
	BiayaJabatan Money `json:"biaya_jabatan,omitempty"`
	PTKPAmount   Money `json:"ptkp_amount,omitempty"`
	PKP          Money `json:"pkp,omitempty"`
	AnnualTax    Money `json:"annual_tax,omitempty"`
	Withheld     Money `json:"withheld,omitempty"`
}

type PayrollRun struct {
	Period    string        `json:"period"`
	Method    string        `json:"method"`
	Lines     []PayrollLine `json:"lines"`
	Gross     Money         `json:"gross"`
	PPH21     Money         `json:"pph21"`
	DTP       Money         `json:"dtp_amount"`
	JournalID *uuid.UUID    `json:"journal_id"`
}

// PTKP setahun per status (PMK 101/PMK.010/2016).
var ptkpYear = map[string]Money{
	"TK/0": 54_000_000_00, "TK/1": 58_500_000_00, "TK/2": 63_000_000_00, "TK/3": 67_500_000_00,
	"K/0": 58_500_000_00, "K/1": 63_000_000_00, "K/2": 67_500_000_00, "K/3": 72_000_000_00,
}

// annualTax menghitung PPh 21 setahun dengan tarif Pasal 17 (UU HPP).
func annualTax(pkp Money) Money {
	bands := []struct {
		size Money
		rate int64
	}{
		{60_000_000_00, 5}, {190_000_000_00, 15}, {250_000_000_00, 25}, {4_500_000_000_00, 30},
	}
	tax := Money(0)
	rest := pkp
	for _, b := range bands {
		if rest <= 0 {
			break
		}
		take := rest
		if take > b.size {
			take = b.size
		}
		tax += (Money(int64(take)*b.rate) + 50) / 100
		rest -= take
	}
	if rest > 0 {
		tax += (rest*35 + 50) / 100
	}
	return tax
}

func (s *Service) Employees(ctx context.Context, cl auth.Claims) (out []PayrollEmployee, err error) {
	out = []PayrollEmployee{}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, code, name, COALESCE(npwp,''), COALESCE(nik,''), ptkp_status, dtp, active
			FROM payroll_employees ORDER BY code`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var e PayrollEmployee
			if err := rows.Scan(&e.ID, &e.Code, &e.Name, &e.NPWP, &e.NIK, &e.PTKPStatus, &e.DTP, &e.Active); err != nil {
				return err
			}
			e.Category = terCategory[e.PTKPStatus]
			out = append(out, e)
		}
		return rows.Err()
	})
	return
}

func normEmployee(in EmployeeInput) (EmployeeInput, error) {
	in.Code = strings.TrimSpace(in.Code)
	in.Name = strings.TrimSpace(in.Name)
	in.NPWP = nonDigits.ReplaceAllString(in.NPWP, "")
	in.NIK = nonDigits.ReplaceAllString(in.NIK, "")
	if in.Code == "" || len(in.Code) > 40 || in.Name == "" || len(in.Name) > 120 {
		return in, ErrInvalid
	}
	if _, ok := terCategory[in.PTKPStatus]; !ok {
		return in, ErrInvalid
	}
	if in.NPWP != "" && !digits16.MatchString(in.NPWP) {
		return in, ErrInvalid
	}
	if in.NIK != "" && !digits16.MatchString(in.NIK) {
		return in, ErrInvalid
	}
	return in, nil
}

func (s *Service) SaveEmployee(ctx context.Context, cl auth.Claims, id uuid.UUID, in EmployeeInput) (out uuid.UUID, err error) {
	in, err = normEmployee(in)
	if err != nil {
		return uuid.Nil, err
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if id == uuid.Nil {
			id = uuid.New()
			_, err := tx.Exec(ctx, `INSERT INTO payroll_employees (id, company_id, code, name, npwp, nik, ptkp_status, dtp, active, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`, id, cl.Company, in.Code, in.Name, nullable(in.NPWP), nullable(in.NIK),
				in.PTKPStatus, in.DTP, in.Active, cl.Account)
			if company.IsUniqueViolation(err) {
				return ErrEmployeeExists
			}
			if err != nil {
				return err
			}
			return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.employee.create", "payroll_employee", id.String(),
				map[string]any{"code": in.Code, "ptkp": in.PTKPStatus})
		}
		tag, err := tx.Exec(ctx, `UPDATE payroll_employees SET code=$1, name=$2, npwp=$3, nik=$4, ptkp_status=$5, dtp=$6, active=$7
			WHERE id=$8`, in.Code, in.Name, nullable(in.NPWP), nullable(in.NIK), in.PTKPStatus, in.DTP, in.Active, id)
		if company.IsUniqueViolation(err) {
			return ErrEmployeeExists
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.employee.update", "payroll_employee", id.String(),
			map[string]any{"code": in.Code, "ptkp": in.PTKPStatus})
	})
	return id, err
}

func (s *Service) DeleteEmployee(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		var used bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_run_lines WHERE employee_id=$1)`, id).Scan(&used); err != nil {
			return err
		}
		if used {
			return ErrConflict
		}
		tag, err := tx.Exec(ctx, `DELETE FROM payroll_employees WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (s *Service) TERBrackets(ctx context.Context, cl auth.Claims, category string) (out []TERBracket, err error) {
	out = []TERBracket{}
	if category != "" && category != "A" && category != "B" && category != "C" {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, category, (min_gross*100)::bigint,
			CASE WHEN max_gross IS NULL THEN NULL ELSE (max_gross*100)::bigint END, rate::text
			FROM payroll_ter_brackets WHERE ($1 = '' OR category=$1) ORDER BY category, min_gross`, category)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var b TERBracket
			if err := rows.Scan(&b.ID, &b.Category, &b.Min, &b.Max, &b.Rate); err != nil {
				return err
			}
			out = append(out, b)
		}
		return rows.Err()
	})
	return
}

// ImportTER mengganti seluruh tabel TER perusahaan. Angka harus dari lampiran resmi.
func (s *Service) ImportTER(ctx context.Context, cl auth.Claims, rows []TERInput) (n int, err error) {
	if len(rows) == 0 || len(rows) > 1000 {
		return 0, ErrInvalid
	}
	type parsed struct {
		cat       string
		min, max  Money
		hasMax    bool
		rateMilli int64
		rateText  string
	}
	list := make([]parsed, 0, len(rows))
	for _, r := range rows {
		cat := strings.ToUpper(strings.TrimSpace(r.Category))
		if cat != "A" && cat != "B" && cat != "C" || r.Min < 0 || (r.Max != nil && *r.Max <= r.Min) {
			return 0, ErrInvalid
		}
		rate, err := strconv.ParseFloat(strings.TrimSpace(r.Rate), 64)
		if err != nil || rate < 0 || rate > 100 {
			return 0, ErrInvalid
		}
		p := parsed{cat: cat, min: r.Min, rateMilli: int64(rate*1000 + 0.5), rateText: strings.TrimSpace(r.Rate)}
		if r.Max != nil {
			p.max, p.hasMax = *r.Max, true
		}
		list = append(list, p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].cat != list[j].cat {
			return list[i].cat < list[j].cat
		}
		return list[i].min < list[j].min
	})
	for i := 1; i < len(list); i++ {
		prev := list[i-1]
		if prev.cat == list[i].cat {
			if !prev.hasMax || list[i].min < prev.max {
				return 0, ErrTEROverlap
			}
		}
	}
	err = s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_ter_brackets`); err != nil {
			return err
		}
		for _, p := range list {
			var max any
			if p.hasMax {
				max = int64(p.max)
			}
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_ter_brackets (company_id, category, min_gross, max_gross, rate)
				VALUES ($1,$2,$3::bigint/100.0,$4::bigint/100.0,$5::numeric)`,
				cl.Company, p.cat, int64(p.min), max, p.rateText); err != nil {
				return err
			}
		}
		// Tabel berubah: verifikasi lama tidak berlaku lagi.
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_ter_verifications`); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.ter_import", "payroll_ter", cl.Company.String(),
			map[string]any{"rows": len(list)})
	})
	return len(list), err
}

// terRate mencari tarif TER untuk satu kategori dan penghasilan bruto bulanan (per 100).
func terRate(ctx context.Context, tx pgx.Tx, category string, gross Money) (rate float64, text string, err error) {
	err = tx.QueryRow(ctx, `SELECT rate::text FROM payroll_ter_brackets
		WHERE category=$1 AND min_gross <= $2::bigint/100.0 AND (max_gross IS NULL OR $2::bigint/100.0 <= max_gross)
		ORDER BY min_gross DESC LIMIT 1`, category, int64(gross)).Scan(&text)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", ErrTERNotFound
	}
	if err != nil {
		return 0, "", err
	}
	rate, err = strconv.ParseFloat(text, 64)
	return rate, text, err
}

func roundPercent(gross Money, rate float64) Money {
	milli := int64(rate*1000 + 0.5)
	return Money((int64(gross)*milli + 50_000) / 100_000)
}

func (s *Service) SavePayrollRun(ctx context.Context, cl auth.Claims, period string, lines []PayrollLineInput) (out PayrollRun, err error) {
	if !periodRe.MatchString(period) || len(lines) == 0 || len(lines) > 5000 {
		return out, ErrInvalid
	}
	december := strings.HasSuffix(period, "-12")
	out = PayrollRun{Period: period, Method: "ter", Lines: []PayrollLine{}}
	if december {
		out.Method = "annual"
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		runID := uuid.New()
		// Slip 1721-A1 yang sudah terbit mengunci perhitungan tahun itu.
		var issued bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payroll_a1_slips WHERE year=$1::text::int)`, period[:4]).Scan(&issued); err != nil {
			return err
		} else if issued {
			return ErrA1Issued
		}
		// Simpan ulang untuk masa yang sama mengganti perhitungan dan jurnal lama.
		oldJournal, err := payrollJournalOf(ctx, tx, period)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_runs WHERE period=$1`, period); err != nil {
			return err
		}
		if err := deletePayrollJournal(ctx, tx, cl, oldJournal); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_runs (id, company_id, period, method, created_by) VALUES ($1,$2,$3,$4,$5)`,
			runID, cl.Company, period, out.Method, cl.Account); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrConflict
			}
			return err
		}
		for _, l := range lines {
			if l.Gross <= 0 || l.Gross > maxMoney {
				return ErrInvalid
			}
			var code, name, ptkp string
			var dtp bool
			err := tx.QueryRow(ctx, `SELECT code, name, ptkp_status, dtp FROM payroll_employees WHERE id=$1 AND active`, l.EmployeeID).
				Scan(&code, &name, &ptkp, &dtp)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrInvalid
			} else if err != nil {
				return err
			}
			cat := terCategory[ptkp]
			pl := PayrollLine{EmployeeID: l.EmployeeID, Code: code, Name: name, PTKPStatus: ptkp,
				Category: cat, Gross: l.Gross, DTP: 0}
			var pph, dtpAmount Money
			if december {
				// Desember: PPh setahun (Pasal 17) dikurangi yang sudah dipotong Jan–Nov.
				var prevGross, withheld Money
				if err := tx.QueryRow(ctx, `SELECT
					COALESCE(SUM((l.gross*100)::bigint),0)::bigint, COALESCE(SUM((l.pph21*100)::bigint),0)::bigint
					FROM payroll_run_lines l JOIN payroll_runs r ON r.id=l.run_id
					WHERE l.employee_id=$1 AND r.period >= $2 AND r.period < $3`,
					l.EmployeeID, period[:4]+"-01", period).Scan(&prevGross, &withheld); err != nil {
					return err
				}
				pl.AnnualGross = prevGross + l.Gross
				pl.BiayaJabatan = pl.AnnualGross * 5 / 100
				if pl.BiayaJabatan > 6_000_000_00 {
					pl.BiayaJabatan = 6_000_000_00
				}
				pl.PTKPAmount = ptkpYear[ptkp]
				if net := pl.AnnualGross - pl.BiayaJabatan - pl.PTKPAmount; net > 0 {
					pl.PKP = (net / 1000) * 1000 // PKP dibulatkan ke bawah ribuan
				}
				pl.AnnualTax = annualTax(pl.PKP)
				pl.Withheld = withheld
				pph = pl.AnnualTax - withheld
				if pph < 0 {
					pph = 0
				}
				pl.Rate = "0"
				if dtp {
					dtpAmount, pph = pph, 0
				}
				pl.PPH21, pl.DTP = pph, dtpAmount
				if _, err := tx.Exec(ctx, `INSERT INTO payroll_run_lines (company_id, run_id, employee_id, gross, rate, pph21, dtp_amount,
					annual_gross, biaya_jabatan, ptkp_amount, pkp, annual_tax, withheld)
					VALUES ($1,$2,$3,$4::bigint/100.0,0,$5::bigint/100.0,$6::bigint/100.0,
					$7::bigint/100.0,$8::bigint/100.0,$9::bigint/100.0,$10::bigint/100.0,$11::bigint/100.0,$12::bigint/100.0)`,
					cl.Company, runID, l.EmployeeID, int64(l.Gross), int64(pph), int64(dtpAmount),
					int64(pl.AnnualGross), int64(pl.BiayaJabatan), int64(pl.PTKPAmount), int64(pl.PKP),
					int64(pl.AnnualTax), int64(pl.Withheld)); err != nil {
					return err
				}
			} else {
				rate, rateText, err := terRate(ctx, tx, cat, l.Gross)
				if err != nil {
					return err
				}
				pph = roundPercent(l.Gross, rate)
				if dtp {
					dtpAmount, pph = pph, 0
				}
				pl.Rate, pl.PPH21, pl.DTP = rateText, pph, dtpAmount
				if _, err := tx.Exec(ctx, `INSERT INTO payroll_run_lines (company_id, run_id, employee_id, gross, rate, pph21, dtp_amount)
					VALUES ($1,$2,$3,$4::bigint/100.0,$5::numeric,$6::bigint/100.0,$7::bigint/100.0)`,
					cl.Company, runID, l.EmployeeID, int64(l.Gross), rateText, int64(pph), int64(dtpAmount)); err != nil {
					return err
				}
			}
			out.Lines = append(out.Lines, pl)
			out.Gross += l.Gross
			out.PPH21 += pph
			out.DTP += dtpAmount
		}
		if st, err := loadPSettingsPayroll(ctx, tx); err != nil {
			return err
		} else if st != nil {
			d, err := periodEndDate(period)
			if err != nil {
				return err
			}
			lines := []Line{{AccountID: st.Salary, Debit: out.Gross, Memo: "Beban gaji " + period}}
			if out.PPH21 > 0 {
				lines = append(lines, Line{AccountID: st.PPH21, Credit: out.PPH21, Memo: "Utang PPh 21 " + period})
			}
			lines = append(lines, Line{AccountID: st.Cash, Credit: out.Gross - out.PPH21, Memo: "Pembayaran gaji " + period})
			jid, err := payrollDraft(ctx, tx, cl, d, "Gaji "+period, lines)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE payroll_runs SET journal_id=$1 WHERE id=$2`, jid, runID); err != nil {
				return err
			}
			out.JournalID = &jid
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.run", "payroll_run", period,
			map[string]any{"lines": len(out.Lines), "pph21": out.PPH21.String()})
	})
	return out, err
}

func (s *Service) PayrollRun(ctx context.Context, cl auth.Claims, period string) (out PayrollRun, err error) {
	out = PayrollRun{Period: period, Lines: []PayrollLine{}}
	if !periodRe.MatchString(period) {
		return out, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		var runID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id, method, journal_id FROM payroll_runs WHERE period=$1`, period).Scan(&runID, &out.Method, &out.JournalID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `SELECT e.id, e.code, e.name, e.ptkp_status,
			(l.gross*100)::bigint, l.rate::text, (l.pph21*100)::bigint, (l.dtp_amount*100)::bigint,
			COALESCE((l.annual_gross*100)::bigint,0), COALESCE((l.biaya_jabatan*100)::bigint,0),
			COALESCE((l.ptkp_amount*100)::bigint,0), COALESCE((l.pkp*100)::bigint,0),
			COALESCE((l.annual_tax*100)::bigint,0), COALESCE((l.withheld*100)::bigint,0)
			FROM payroll_run_lines l JOIN payroll_employees e ON e.id=l.employee_id
			WHERE l.run_id=$1 ORDER BY e.code`, runID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var l PayrollLine
			if err := rows.Scan(&l.EmployeeID, &l.Code, &l.Name, &l.PTKPStatus, &l.Gross, &l.Rate, &l.PPH21, &l.DTP,
				&l.AnnualGross, &l.BiayaJabatan, &l.PTKPAmount, &l.PKP, &l.AnnualTax, &l.Withheld); err != nil {
				return err
			}
			l.Category = terCategory[l.PTKPStatus]
			out.Lines = append(out.Lines, l)
			out.Gross += l.Gross
			out.PPH21 += l.PPH21
			out.DTP += l.DTP
		}
		return rows.Err()
	})
	return out, err
}

func (s *Service) PayrollRuns(ctx context.Context, cl auth.Claims, year int) (out []PayrollRun, err error) {
	out = []PayrollRun{}
	if year < 2000 || year > 2100 {
		return nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT r.period, COALESCE(SUM((l.gross*100)::bigint),0)::bigint,
			COALESCE(SUM((l.pph21*100)::bigint),0)::bigint, COALESCE(SUM((l.dtp_amount*100)::bigint),0)::bigint
			FROM payroll_runs r LEFT JOIN payroll_run_lines l ON l.run_id=r.id
			WHERE r.period LIKE $1 GROUP BY r.period ORDER BY r.period`, fmt.Sprintf("%d-%%", year))
		if err != nil {
			return err
		}
		out, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (PayrollRun, error) {
			var v PayrollRun
			v.Lines = []PayrollLine{}
			return v, r.Scan(&v.Period, &v.Gross, &v.PPH21, &v.DTP)
		})
		return err
	})
	return out, err
}

// TERReference mengembalikan templat CSV resmi yang bisa langsung diimpor.
func TERReference() (filename, content, source string) {
	return "templat-ter-pph21.csv", terReferenceCSV, terReferenceSource
}

type TERCheck struct {
	Category string `json:"category"`
	Min      Money  `json:"min"`
	Max      *Money `json:"max"`
	Rate     string `json:"rate"`
}

type TERVerifyResult struct {
	Match       bool       `json:"match"`
	Rows        int        `json:"rows"`
	Expected    int        `json:"expected"`
	Differences []string   `json:"differences"`
	Source      string     `json:"source"`
	Checked     []TERCheck `json:"checked,omitempty"`
}

type TERStatus struct {
	Verified   bool   `json:"verified"`
	Rows       int    `json:"rows"`
	VerifiedAt string `json:"verified_at"`
	Source     string `json:"source"`
}

type terRefRow struct {
	Category string
	Min, Max Money
	HasMax   bool
	Rate     float64
}

func parseTERReference() []terRefRow {
	lines := strings.Split(strings.TrimSpace(terReferenceCSV), "\n")
	out := make([]terRefRow, 0, len(lines)-1)
	for _, line := range lines[1:] {
		p := strings.Split(line, ",")
		if len(p) != 4 {
			continue
		}
		min, _ := strconv.ParseInt(p[1], 10, 64)
		rate, _ := strconv.ParseFloat(p[3], 64)
		r := terRefRow{Category: p[0], Min: Money(min * 100), Rate: rate} // CSV dalam rupiah, Money dalam sen
		if p[2] != "" {
			max, _ := strconv.ParseInt(p[2], 10, 64)
			r.Max, r.HasMax = Money(max*100), true
		}
		out = append(out, r)
	}
	return out
}

func rateText(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}

// VerifyTER membandingkan tabel TER perusahaan dengan tabel resmi, lalu mencatat hasilnya bila cocok.
func (s *Service) VerifyTER(ctx context.Context, cl auth.Claims) (out TERVerifyResult, err error) {
	ref := parseTERReference()
	out = TERVerifyResult{Expected: len(ref), Differences: []string{}, Source: terReferenceSource}
	err = s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT category, (min_gross*100)::bigint,
			CASE WHEN max_gross IS NULL THEN NULL ELSE (max_gross*100)::bigint END, rate::text
			FROM payroll_ter_brackets ORDER BY category, min_gross`)
		if err != nil {
			return err
		}
		defer rows.Close()
		type cur struct {
			cat    string
			min    Money
			max    *Money
			hasMax bool
			rate   string
		}
		list := []cur{}
		for rows.Next() {
			var c cur
			if err := rows.Scan(&c.cat, &c.min, &c.max, &c.rate); err != nil {
				return err
			}
			c.hasMax = c.max != nil
			list = append(list, c)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		out.Rows = len(list)
		out.Match = len(list) == len(ref)
		for i := 0; i < len(list) && i < len(ref); i++ {
			c, r := list[i], ref[i]
			rate := 0.0
			rate, _ = strconv.ParseFloat(c.rate, 64)
			same := c.cat == r.Category && c.min == r.Min && c.hasMax == r.HasMax && rate == r.Rate &&
				(!c.hasMax || *c.max == r.Max)
			if !same {
				if len(out.Differences) < 10 {
					out.Differences = append(out.Differences, fmt.Sprintf("%s baris %d: %s–%s tarif %s, seharusnya %s–%s tarif %s",
						c.cat, i+1, c.min.String(), maxText(c.max), c.rate, r.Min.String(), maxText(maxPtr(r)), rateText(r.Rate)))
				}
				out.Match = false
			}
		}
		if len(list) != len(ref) && len(out.Differences) < 10 {
			out.Differences = append(out.Differences, fmt.Sprintf("Jumlah baris %d, seharusnya %d", len(list), len(ref)))
		}
		if !out.Match {
			return nil
		}
		_, err = tx.Exec(ctx, `INSERT INTO payroll_ter_verifications (company_id, rows, source, verified_by)
			VALUES ($1,$2,$3,$4)
			ON CONFLICT (company_id) DO UPDATE SET rows=EXCLUDED.rows, source=EXCLUDED.source,
				verified_by=EXCLUDED.verified_by, verified_at=now()`, cl.Company, len(list), terReferenceSource, cl.Account)
		if err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.ter_verify", "payroll_ter", cl.Company.String(),
			map[string]any{"rows": len(list), "source": terReferenceSource})
	})
	return out, err
}

func maxText(m *Money) string {
	if m == nil {
		return "tanpa batas"
	}
	return m.String()
}

func maxPtr(r terRefRow) *Money {
	if !r.HasMax {
		return nil
	}
	return &r.Max
}

func (s *Service) TERVerification(ctx context.Context, cl auth.Claims) (out TERStatus, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		var count int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM payroll_ter_brackets`).Scan(&count); err != nil {
			return err
		}
		out.Rows = count
		var verifiedRows int
		err := tx.QueryRow(ctx, `SELECT rows, source, to_char(verified_at,'YYYY-MM-DD HH24:MI')
			FROM payroll_ter_verifications`).Scan(&verifiedRows, &out.Source, &out.VerifiedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			out.Verified = false
			return nil
		}
		if err != nil {
			return err
		}
		out.Verified = verifiedRows == count
		return nil
	})
	return out, err
}

// --- handler

func (h *Handler) payrollTERTemplate(w http.ResponseWriter, r *http.Request) {
	name, content, source := TERReference()
	write(w, http.StatusOK, map[string]any{"filename": name, "content": content, "source": source})
}

func (h *Handler) payrollTERVerify(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.VerifyTER(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) payrollTERStatus(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.TERVerification(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) payrollEmployees(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Employees(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) savePayrollEmployee(w http.ResponseWriter, r *http.Request) {
	var in EmployeeInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.SaveEmployee(r.Context(), claims(r), uuid.Nil, in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) updatePayrollEmployee(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in EmployeeInput
	if !body(w, r, &in) {
		return
	}
	if _, err := h.svc.SaveEmployee(r.Context(), claims(r), id, in); err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"id": id})
}

func (h *Handler) deletePayrollEmployee(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteEmployee(r.Context(), claims(r), id))
	}
}

func (h *Handler) payrollTER(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.TERBrackets(r.Context(), claims(r), r.URL.Query().Get("category"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) payrollTERImport(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rows []TERInput `json:"rows"`
	}
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.ImportTER(r.Context(), claims(r), in.Rows)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"rows": n})
}

func (h *Handler) savePayrollRun(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Period string             `json:"period"`
		Lines  []PayrollLineInput `json:"lines"`
	}
	if !body(w, r, &in) {
		return
	}
	out, err := h.svc.SavePayrollRun(r.Context(), claims(r), in.Period, in.Lines)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) payrollRun(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PayrollRun(r.Context(), claims(r), r.URL.Query().Get("period"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) payrollRuns(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	out, err := h.svc.PayrollRuns(r.Context(), claims(r), year)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}
