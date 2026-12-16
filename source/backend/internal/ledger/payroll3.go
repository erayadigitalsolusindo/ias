package ledger

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

// W32: PPh 26 atas penghasilan yang dibayar ke bukan penduduk (Wajib Pajak luar negeri).
// Tarif umum 20% dari bruto; tarif P3B dapat lebih rendah dan diisi operator.

type PPh26 struct {
	ID        uuid.UUID  `json:"id"`
	Date      string     `json:"date"`
	Recipient string     `json:"recipient"`
	Country   string     `json:"country"`
	Gross     Money      `json:"gross"`
	Rate      string     `json:"rate"`
	PPH26     Money      `json:"pph26"`
	Note      string     `json:"note"`
	JournalID *uuid.UUID `json:"journal_id"`
}

type PPh26Input struct {
	Date      string `json:"date"`
	Recipient string `json:"recipient"`
	Country   string `json:"country"`
	Gross     Money  `json:"gross"`
	Rate      string `json:"rate"`
	Note      string `json:"note"`
}

func (s *Service) SavePPH26(ctx context.Context, cl auth.Claims, in PPh26Input) (out PPh26, err error) {
	in.Recipient, in.Country, in.Note = strings.TrimSpace(in.Recipient), strings.TrimSpace(in.Country), strings.TrimSpace(in.Note)
	in.Rate = strings.TrimSpace(in.Rate)
	if in.Rate == "" {
		in.Rate = "20"
	}
	rate := parseRate(in.Rate)
	d, err := parseDate(in.Date)
	if err != nil || d.Year() < 2000 || d.Year() > 2100 || in.Recipient == "" || len(in.Recipient) > 120 ||
		len(in.Country) > 60 || len(in.Note) > 300 || in.Gross <= 0 || in.Gross > maxMoney ||
		rate <= 0 || rate > 200000 { // batas 20% (rate = persen × 10000)
		return out, ErrInvalid
	}
	pph := roundPercent(in.Gross, float64(rate)/10000)
	out = PPh26{ID: uuid.New(), Date: d.Format("2006-01-02"), Recipient: in.Recipient, Country: in.Country,
		Gross: in.Gross, Rate: in.Rate, PPH26: pph, Note: in.Note}
	id := out.ID
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO payroll_pph26 (id, company_id, pdate, recipient, country, gross, rate, pph26, note, created_by)
			VALUES ($1,$2,$3,$4,$5,$6::bigint/100.0,$7::numeric,$8::bigint/100.0,$9,$10)`,
			id, cl.Company, d, in.Recipient, in.Country, int64(in.Gross), in.Rate, int64(pph), in.Note, cl.Account); err != nil {
			return err
		}
		st, err := loadPSettingsPayroll(ctx, tx)
		if err != nil {
			return err
		}
		if st != nil {
			lines := []Line{{AccountID: st.Salary, Debit: in.Gross, Memo: "PPh 26 " + in.Recipient}}
			if pph > 0 {
				lines = append(lines, Line{AccountID: st.PPH21, Credit: pph, Memo: "Utang PPh 26"})
			}
			lines = append(lines, Line{AccountID: st.Cash, Credit: in.Gross - pph, Memo: "Pembayaran ke luar negeri"})
			jid, err := payrollDraft(ctx, tx, cl, d, "PPh 26 "+in.Recipient, lines)
			if err != nil {
				return err
			}
			out.JournalID = &jid
			if _, err := tx.Exec(ctx, `UPDATE payroll_pph26 SET journal_id=$1 WHERE id=$2`, jid, id); err != nil {
				return err
			}
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.pph26", "payroll_pph26", id.String(),
			map[string]any{"gross": in.Gross.String(), "pph26": pph.String()})
	})
	return out, err
}

func (s *Service) PPH26List(ctx context.Context, cl auth.Claims) (out []PPh26, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) (err error) {
		out, err = loadPPH26(ctx, tx, 0)
		return err
	})
	return out, err
}

// loadPPH26: year 0 = semua tahun.
func loadPPH26(ctx context.Context, tx pgx.Tx, year int) ([]PPh26, error) {
	out := []PPh26{}
	rows, err := tx.Query(ctx, `SELECT id, to_char(pdate,'YYYY-MM-DD'), recipient, country,
		(gross*100)::bigint, rate::text, (pph26*100)::bigint, note, journal_id
		FROM payroll_pph26
		WHERE $1 = 0 OR EXTRACT(YEAR FROM pdate) = $1 ORDER BY pdate DESC, created_at DESC`, year)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p PPh26
		if err := rows.Scan(&p.ID, &p.Date, &p.Recipient, &p.Country, &p.Gross, &p.Rate, &p.PPH26, &p.Note, &p.JournalID); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Service) DeletePPH26(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		var jid *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT journal_id FROM payroll_pph26 WHERE id=$1`, id).Scan(&jid)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if err := checkDraftJournal(ctx, tx, jid); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM payroll_pph26 WHERE id=$1`, id); err != nil {
			return err
		}
		if err := deletePayrollJournal(ctx, tx, cl, jid); err != nil {
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "payroll.pph26_delete", "payroll_pph26", id.String(), nil)
	})
}

func (h *Handler) payrollPPH26(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.PPH26List(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) savePayrollPPH26(w http.ResponseWriter, r *http.Request) {
	var in PPh26Input
	if !body(w, r, &in) {
		return
	}
	out, err := h.svc.SavePPH26(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) deletePayrollPPH26(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeletePPH26(r.Context(), claims(r), id))
	}
}
