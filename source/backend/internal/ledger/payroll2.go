package ledger

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W31: setelan akun gaji, honorarium PPh 21, dan jurnal gaji otomatis.

type PayrollSettings struct {
	Salary *uuid.UUID `json:"salary_account_id"`
	PPH21  *uuid.UUID `json:"pph21_account_id"`
	Cash   *uuid.UUID `json:"cash_account_id"`
}

func (s *Service) PayrollSettings(ctx context.Context, cl auth.Claims) (out PayrollSettings, err error) {
	err = s.co.Do(ctx, cl, "settings", "view", func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT salary_account_id, pph21_account_id, cash_account_id FROM payroll_settings`).
			Scan(&out.Salary, &out.PPH21, &out.Cash)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return out, err
}

func (s *Service) SavePayrollSettings(ctx context.Context, cl auth.Claims, in PayrollSettings) error {
	if in.Salary == nil || in.PPH21 == nil || in.Cash == nil {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "settings", "edit", func(tx pgx.Tx) error {
		for _, c := range []struct {
			id      *uuid.UUID
			classes []string
			cash    bool
		}{{in.Salary, []string{"expense", "cogs", "other_expense"}, false},
			{in.PPH21, []string{"liability"}, false}, {in.Cash, []string{"asset"}, true}} {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM gl_accounts WHERE id=$1 AND active AND NOT is_group AND class = ANY($2) AND (NOT $3 OR is_cash_bank))`,
				c.id, c.classes, c.cash).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrAccountInvalid
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_settings (company_id, salary_account_id, pph21_account_id, cash_account_id)
			VALUES ($1,$2,$3,$4) ON CONFLICT (company_id) DO UPDATE SET salary_account_id=$2, pph21_account_id=$3, cash_account_id=$4, updated_at=now()`,
			cl.Company, in.Salary, in.PPH21, in.Cash); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.settings", "payroll_settings", cl.Company.String(), nil)
	})
}

type loadPayrollSettings struct {
	Salary, PPH21, Cash uuid.UUID
}

func loadPSettingsPayroll(ctx context.Context, tx pgx.Tx) (*loadPayrollSettings, error) {
	var v loadPayrollSettings
	err := tx.QueryRow(ctx, `SELECT salary_account_id, pph21_account_id, cash_account_id FROM payroll_settings`).
		Scan(&v.Salary, &v.PPH21, &v.Cash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// payrollDraft membuat jurnal gaji sebagai draf agar bisa diganti saat hitungan diulang.
// Posting dilakukan lewat menu Jurnal seperti jurnal lain.
func payrollDraft(ctx context.Context, tx pgx.Tx, cl auth.Claims, d time.Time, memo string, lines []Line) (uuid.UUID, error) {
	id := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO journals (id, company_id, journal_date, memo, created_by) VALUES ($1,$2,$3,$4,$5)`,
		id, cl.Company, d, memo, cl.Account); err != nil {
		return uuid.Nil, err
	}
	if err := saveLines(ctx, tx, cl.Company, id, lines); err != nil {
		return uuid.Nil, err
	}
	return id, activity.Log(ctx, tx, cl.Company, cl.Account, "journal.create", "journal", id.String(), map[string]any{"lines": len(lines)})
}

// payrollJournalOf mengambil jurnal gaji lama suatu masa (bila ada) sebelum run dihapus.
func payrollJournalOf(ctx context.Context, tx pgx.Tx, period string) (*uuid.UUID, error) {
	var jid *uuid.UUID
	err := tx.QueryRow(ctx, `SELECT journal_id FROM payroll_runs WHERE period=$1`, period).Scan(&jid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return jid, err
}

// checkDraftJournal menolak jurnal yang sudah diposting: jurnal terposting tidak boleh dihapus
// atau diganti, jadi pengguna harus membaliknya lewat menu Jurnal.
func checkDraftJournal(ctx context.Context, tx pgx.Tx, jid *uuid.UUID) error {
	if jid == nil {
		return nil
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM journals WHERE id=$1`, *jid).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	}
	if status != "draft" {
		return ErrPayrollJournalPosted
	}
	return nil
}

// deletePayrollJournal menghapus jurnal draf beserta barisnya.
func deletePayrollJournal(ctx context.Context, tx pgx.Tx, cl auth.Claims, jid *uuid.UUID) error {
	if jid == nil {
		return nil
	}
	if err := checkDraftJournal(ctx, tx, jid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journal_lines WHERE journal_id=$1`, *jid); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM journals WHERE id=$1`, *jid); err != nil {
		return err
	}
	return activity.Log(ctx, tx, cl.Company, cl.Account, "journal.delete", "journal", jid.String(), map[string]any{})
}

// periodEndDate: hari terakhir masa YYYY-MM.
func periodEndDate(period string) (time.Time, error) {
	d, err := time.Parse("2006-01", period)
	if err != nil {
		return time.Time{}, ErrInvalid
	}
	return d.AddDate(0, 1, -1), nil
}

// --- Honorarium PPh 21 (bukan pegawai) ---

type Honorarium struct {
	ID        uuid.UUID  `json:"id"`
	Date      string     `json:"date"`
	Kind      string     `json:"kind"`
	Recipient string     `json:"recipient"`
	NPWP      string     `json:"npwp"`
	Gross     Money      `json:"gross"`
	DPP       Money      `json:"dpp"`
	PPH21     Money      `json:"pph21"`
	Note      string     `json:"note"`
	JournalID *uuid.UUID `json:"journal_id"`
}

type HonorariumInput struct {
	Date      string `json:"date"`
	Kind      string `json:"kind"`
	Recipient string `json:"recipient"`
	NPWP      string `json:"npwp"`
	Gross     Money  `json:"gross"`
	Note      string `json:"note"`
}

// honorTax: DPP 50% bruto dengan tarif Pasal 17. Pekerja harian ≤450rb bebas, ≤2,5jt 0,5%,
// di atas 2,5jt memakai 50% bruto × Pasal 17 (PMK 168/2023).
func honorTax(kind string, gross Money) (dpp, pph Money, err error) {
	switch kind {
	case "bukan_pegawai":
		dpp = gross / 2
	case "harian":
		if gross <= 450_000_00 {
			return 0, 0, nil
		}
		if gross <= 2_500_000_00 {
			return gross, roundPercent(gross, 0.5), nil
		}
		dpp = gross / 2
	default:
		return 0, 0, ErrInvalid
	}
	return dpp, annualTax(roundDown1000(dpp)), nil
}

func roundDown1000(m Money) Money { return (m / 1000) * 1000 }

func (s *Service) SaveHonorarium(ctx context.Context, cl auth.Claims, in HonorariumInput) (out Honorarium, err error) {
	in.Recipient, in.NPWP, in.Note = strings.TrimSpace(in.Recipient), nonDigits.ReplaceAllString(in.NPWP, ""), strings.TrimSpace(in.Note)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || in.Recipient == "" || len(in.Recipient) > 120 ||
		len(in.Note) > 300 || in.Gross <= 0 || in.Gross > maxMoney || (in.Kind != "bukan_pegawai" && in.Kind != "harian") {
		return out, ErrInvalid
	}
	dpp, pph, err := honorTax(in.Kind, in.Gross)
	if err != nil {
		return out, err
	}
	out = Honorarium{ID: uuid.New(), Date: d.Format("2006-01-02"), Kind: in.Kind, Recipient: in.Recipient,
		NPWP: in.NPWP, Gross: in.Gross, DPP: dpp, PPH21: pph, Note: in.Note}
	id := out.ID
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_honoraria (id, company_id, hdate, kind, recipient, npwp, gross, dpp, pph21, note, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7::bigint/100.0,$8::bigint/100.0,$9::bigint/100.0,$10,$11)`,
			id, cl.Company, d, in.Kind, in.Recipient, in.NPWP, int64(in.Gross), int64(dpp), int64(pph), in.Note, cl.Account); err != nil {
			return err
		}
		st, err := loadPSettingsPayroll(ctx, tx)
		if err != nil {
			return err
		}
		if st != nil {
			lines := []Line{{AccountID: st.Salary, Debit: in.Gross, Memo: "Honorarium " + in.Recipient}}
			if pph > 0 {
				lines = append(lines, Line{AccountID: st.PPH21, Credit: pph, Memo: "PPh 21 honorarium"})
			}
			lines = append(lines, Line{AccountID: st.Cash, Credit: in.Gross - pph, Memo: "Pembayaran honorarium"})
			jid, err := payrollDraft(ctx, tx, cl, d, "Honorarium "+in.Recipient, lines)
			if err != nil {
				return err
			}
			out.JournalID = &jid
			if _, err := tx.Exec(ctx, `UPDATE payroll_honoraria SET journal_id=$1 WHERE id=$2`, jid, id); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.honorarium", "payroll_honorarium", id.String(),
			map[string]any{"gross": in.Gross.String(), "pph21": pph.String()})
	})
	return out, err
}

func (s *Service) Honoraria(ctx context.Context, cl auth.Claims) (out []Honorarium, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) (err error) {
		out, err = loadHonoraria(ctx, tx, 0)
		return err
	})
	return out, err
}

// loadHonoraria: year 0 = semua tahun.
func loadHonoraria(ctx context.Context, tx pgx.Tx, year int) ([]Honorarium, error) {
	out := []Honorarium{}
	rows, err := tx.Query(ctx, `SELECT id, to_char(hdate,'YYYY-MM-DD'), kind, recipient, npwp,
		(gross*100)::bigint, (dpp*100)::bigint, (pph21*100)::bigint, note, journal_id
		FROM payroll_honoraria
		WHERE $1 = 0 OR EXTRACT(YEAR FROM hdate) = $1 ORDER BY hdate DESC, created_at DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var h Honorarium
		if err := rows.Scan(&h.ID, &h.Date, &h.Kind, &h.Recipient, &h.NPWP, &h.Gross, &h.DPP, &h.PPH21, &h.Note, &h.JournalID); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Service) DeleteHonorarium(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		var jid *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT journal_id FROM payroll_honoraria WHERE id=$1`, id).Scan(&jid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := checkDraftJournal(ctx, tx, jid); err != nil {
			return err
		}
		ct, err := tx.Exec(ctx, `DELETE FROM payroll_honoraria WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if ct.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := deletePayrollJournal(ctx, tx, cl, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.honorarium_delete", "payroll_honorarium", id.String(), nil)
	})
}

// --- handler ---

func (h *Handler) payrollSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PayrollSettings(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) savePayrollSettings(w http.ResponseWriter, r *http.Request) {
	var in PayrollSettings
	if !body(w, r, &in) {
		return
	}
	done(w, h.svc.SavePayrollSettings(r.Context(), claims(r), in))
}

func (h *Handler) payrollHonoraria(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Honoraria(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) savePayrollHonorarium(w http.ResponseWriter, r *http.Request) {
	var in HonorariumInput
	if !body(w, r, &in) {
		return
	}
	out, err := h.svc.SaveHonorarium(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) deletePayrollHonorarium(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteHonorarium(r.Context(), claims(r), id))
	}
}
