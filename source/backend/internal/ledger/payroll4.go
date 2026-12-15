package ledger

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W33: bukti potong PPh 21 tahunan (1721-A1). Hanya membaca hasil payroll (run Desember);
// angka disalin saat terbit supaya cetak ulang selalu sama. Tidak ada jurnal.

type A1Month struct {
	Period string `json:"period"`
	Gross  Money  `json:"gross"`
	PPH21  Money  `json:"pph21"`
}

type A1Slip struct {
	ID           uuid.UUID `json:"id"`
	EmployeeID   uuid.UUID `json:"employee_id"`
	Year         int       `json:"year"`
	Number       string    `json:"number"`
	IssueDate    string    `json:"issue_date"`
	Name         string    `json:"name"`
	NPWP         string    `json:"npwp"`
	NIK          string    `json:"nik"`
	PTKPStatus   string    `json:"ptkp_status"`
	FirstPeriod  string    `json:"first_period"`
	LastPeriod   string    `json:"last_period"`
	Gross        Money     `json:"gross_total"`
	BiayaJabatan Money     `json:"biaya_jabatan"`
	PTKPAmount   Money     `json:"ptkp_amount"`
	PKP          Money     `json:"pkp"`
	AnnualTax    Money     `json:"annual_tax"`
	WithheldJN   Money     `json:"withheld_jan_nov"`
	PPH21Dec     Money     `json:"pph21_december"`
	DTP          Money     `json:"dtp_total"`
	Signer       string    `json:"signer_name"`
	Months       []A1Month `json:"months"`
}

type A1Pending struct {
	EmployeeID uuid.UUID `json:"employee_id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	Ready      bool      `json:"ready"` // false: belum ada perhitungan Desember
}

type A1List struct {
	CompanyName string      `json:"company_name"`
	CompanyNPWP string      `json:"company_npwp"`
	Slips       []A1Slip    `json:"slips"`
	Pending     []A1Pending `json:"pending"`
}

type A1Input struct {
	Year       int        `json:"year"`
	EmployeeID *uuid.UUID `json:"employee_id"`
	IssueDate  string     `json:"issue_date"`
	Signer     string     `json:"signer_name"`
}

func (s *Service) A1List(ctx context.Context, cl auth.Claims, year int) (out A1List, err error) {
	out = A1List{Slips: []A1Slip{}, Pending: []A1Pending{}}
	if year < 2000 || year > 2100 {
		return out, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		var npwp *string
		if err := tx.QueryRow(ctx, `SELECT name, npwp FROM companies WHERE id=$1`, cl.Company).Scan(&out.CompanyName, &npwp); err != nil {
			return err
		}
		if npwp != nil {
			out.CompanyNPWP = *npwp
		}
		rows, err := tx.Query(ctx, `SELECT id, employee_id, year, number, to_char(issue_date,'YYYY-MM-DD'), employee_name,
			COALESCE(npwp,''), COALESCE(nik,''), ptkp_status, first_period, last_period,
			(gross_total*100)::bigint, (biaya_jabatan*100)::bigint, (ptkp_amount*100)::bigint, (pkp*100)::bigint,
			(annual_tax*100)::bigint, (withheld_jan_nov*100)::bigint, (pph21_december*100)::bigint, (dtp_total*100)::bigint,
			signer_name, months FROM payroll_a1_slips WHERE year=$1 ORDER BY number`, year)
		if err != nil {
			return err
		}
		out.Slips, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v A1Slip, err error) {
			err = r.Scan(&v.ID, &v.EmployeeID, &v.Year, &v.Number, &v.IssueDate, &v.Name, &v.NPWP, &v.NIK, &v.PTKPStatus,
				&v.FirstPeriod, &v.LastPeriod, &v.Gross, &v.BiayaJabatan, &v.PTKPAmount, &v.PKP, &v.AnnualTax,
				&v.WithheldJN, &v.PPH21Dec, &v.DTP, &v.Signer, &v.Months)
			return
		})
		if err != nil {
			return err
		}
		// Karyawan yang punya perhitungan tahun ini tetapi belum diterbitkan slipnya.
		rows, err = tx.Query(ctx, `SELECT e.id, e.code, e.name,
			EXISTS (SELECT 1 FROM payroll_run_lines l JOIN payroll_runs r ON r.id=l.run_id
			        WHERE l.employee_id=e.id AND r.period=$2)
			FROM payroll_employees e
			WHERE EXISTS (SELECT 1 FROM payroll_run_lines l JOIN payroll_runs r ON r.id=l.run_id
			              WHERE l.employee_id=e.id AND r.period LIKE $1)
			  AND NOT EXISTS (SELECT 1 FROM payroll_a1_slips s WHERE s.employee_id=e.id AND s.year=$3)
			ORDER BY e.code`, strconv.Itoa(year)+"-%", strconv.Itoa(year)+"-12", year)
		if err != nil {
			return err
		}
		out.Pending, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (v A1Pending, err error) {
			err = r.Scan(&v.EmployeeID, &v.Code, &v.Name, &v.Ready)
			return
		})
		return err
	})
	return out, err
}

// IssueA1 menerbitkan slip untuk satu karyawan (EmployeeID) atau semua yang sudah punya run Desember.
// Yang sudah diterbitkan dilewati. Mengembalikan jumlah slip baru.
func (s *Service) IssueA1(ctx context.Context, cl auth.Claims, in A1Input) (n int, err error) {
	in.Signer = strings.TrimSpace(in.Signer)
	d, derr := parseDate(in.IssueDate)
	if derr != nil || in.Year < 2000 || in.Year > 2100 || d.Year() < in.Year || in.Signer == "" || len(in.Signer) > 120 {
		return 0, ErrInvalid
	}
	dec := strconv.Itoa(in.Year) + "-12"
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		type cand struct {
			A1Slip
			npwp, nik *string
		}
		rows, err := tx.Query(ctx, `SELECT e.id, e.name, e.npwp, e.nik, e.ptkp_status,
			(d.annual_gross*100)::bigint, (d.biaya_jabatan*100)::bigint, (d.ptkp_amount*100)::bigint, (d.pkp*100)::bigint,
			(d.annual_tax*100)::bigint, (d.withheld*100)::bigint, (d.pph21*100)::bigint
			FROM payroll_employees e
			JOIN payroll_run_lines d ON d.employee_id=e.id
			JOIN payroll_runs r ON r.id=d.run_id AND r.period=$1
			WHERE ($2::uuid IS NULL OR e.id=$2)
			  AND NOT EXISTS (SELECT 1 FROM payroll_a1_slips s WHERE s.employee_id=e.id AND s.year=$3)
			ORDER BY e.code`, dec, in.EmployeeID, in.Year)
		if err != nil {
			return err
		}
		cs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (v cand, err error) {
			err = r.Scan(&v.EmployeeID, &v.Name, &v.npwp, &v.nik, &v.PTKPStatus, &v.Gross, &v.BiayaJabatan, &v.PTKPAmount,
				&v.PKP, &v.AnnualTax, &v.WithheldJN, &v.PPH21Dec)
			return
		})
		if err != nil {
			return err
		}
		if len(cs) == 0 && in.EmployeeID != nil {
			return ErrA1NotReady
		}
		for _, c := range cs {
			mrows, err := tx.Query(ctx, `SELECT r.period, (l.gross*100)::bigint, (l.pph21*100)::bigint, (l.dtp_amount*100)::bigint
				FROM payroll_run_lines l JOIN payroll_runs r ON r.id=l.run_id
				WHERE l.employee_id=$1 AND r.period LIKE $2 ORDER BY r.period`, c.EmployeeID, strconv.Itoa(in.Year)+"-%")
			if err != nil {
				return err
			}
			var dtp Money
			months, err := pgx.CollectRows(mrows, func(r pgx.CollectableRow) (m A1Month, err error) {
				var x Money
				err = r.Scan(&m.Period, &m.Gross, &m.PPH21, &x)
				dtp += x
				return
			})
			if err != nil {
				return err
			}
			num, err := nextNumber(ctx, tx, cl.Company, "tax_1721a1", in.Year)
			if err != nil {
				return err
			}
			id := uuid.New()
			if _, err := tx.Exec(ctx, `INSERT INTO payroll_a1_slips (id, company_id, employee_id, year, number, issue_date, employee_name,
				npwp, nik, ptkp_status, first_period, last_period, gross_total, biaya_jabatan, ptkp_amount, pkp, annual_tax,
				withheld_jan_nov, pph21_december, dtp_total, signer_name, months, created_by)
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13::bigint/100.0,$14::bigint/100.0,$15::bigint/100.0,$16::bigint/100.0,
				$17::bigint/100.0,$18::bigint/100.0,$19::bigint/100.0,$20::bigint/100.0,$21,$22,$23)`,
				id, cl.Company, c.EmployeeID, in.Year, num, d, c.Name, c.npwp, c.nik, c.PTKPStatus,
				months[0].Period, months[len(months)-1].Period, int64(c.Gross), int64(c.BiayaJabatan), int64(c.PTKPAmount),
				int64(c.PKP), int64(c.AnnualTax), int64(c.WithheldJN), int64(c.PPH21Dec), int64(dtp), in.Signer, months, cl.Account); err != nil {
				return err
			}
			if err := activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.a1", "payroll_a1_slip", id.String(),
				map[string]any{"number": num, "year": in.Year}); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}

func (s *Service) DeleteA1(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		var num string
		err := tx.QueryRow(ctx, `DELETE FROM payroll_a1_slips WHERE id=$1 RETURNING number`, id).Scan(&num)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.a1_delete", "payroll_a1_slip", id.String(), map[string]any{"number": num})
	})
}

func (h *Handler) payrollA1(w http.ResponseWriter, r *http.Request) {
	y := 0
	for _, c := range r.URL.Query().Get("year") {
		if c < '0' || c > '9' || y > 9999 {
			fail(w, ErrInvalid)
			return
		}
		y = y*10 + int(c-'0')
	}
	out, err := h.svc.A1List(r.Context(), claims(r), y)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) issuePayrollA1(w http.ResponseWriter, r *http.Request) {
	var in A1Input
	if !body(w, r, &in) {
		return
	}
	n, err := h.svc.IssueA1(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]int{"issued": n})
}

func (h *Handler) deletePayrollA1(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteA1(r.Context(), claims(r), id))
	}
}
