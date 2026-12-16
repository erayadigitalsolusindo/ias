package ledger

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
	"siak/internal/company"
)

// W23: faktur pajak masukan (NSFP penjual, masa dikreditkan, B3) dan nota retur dari nota kredit.
// Faktur masukan membaca tagihan pembelian; jurnal tidak berubah.

var periodRe = regexp.MustCompile(`^[0-9]{4}-(0[1-9]|1[0-2])$`)

var b3Reasons = map[string]bool{"incomplete": true, "no_relation": true, "exempt": true, "other": true}

type TaxInInput struct {
	BillID     uuid.UUID `json:"purchase_bill_id"`
	NSFP       string    `json:"nsfp"`
	Date       string    `json:"date"`
	Period     string    `json:"period"`
	Creditable *bool     `json:"creditable"`
	B3Reason   string    `json:"b3_reason"`
	Note       string    `json:"note"`
}

type TaxInDoc struct {
	ID           uuid.UUID `json:"id"`
	BillID       uuid.UUID `json:"purchase_bill_id"`
	BillNumber   string    `json:"bill_number"`
	NSFP         string    `json:"nsfp"`
	SellerName   string    `json:"seller_name"`
	SellerNPWP   string    `json:"seller_npwp"`
	Date         string    `json:"date"`
	Period       string    `json:"period"`
	DPP          Money     `json:"dpp"`
	PPN          Money     `json:"ppn"`
	Creditable   bool      `json:"creditable"`
	B3Reason     string    `json:"b3_reason"`
	Note         string    `json:"note"`
	BillDate     string    `json:"bill_date"`
	BillCredited bool      `json:"bill_creditable"`
}

type TaxReturnNote struct {
	ID           uuid.UUID  `json:"id"`
	CreditNoteID uuid.UUID  `json:"sales_invoice_id"`
	CreditNumber string     `json:"credit_number"`
	TaxOutID     *uuid.UUID `json:"tax_out_invoice_id"`
	SerialNumber string     `json:"serial_number"`
	Number       string     `json:"number"`
	Date         string     `json:"date"`
	DPP          Money      `json:"dpp"`
	PPN          Money      `json:"ppn"`
}

func monthOf(d string) string { return d[:7] }

func addMonths(p string, n int) string {
	t, err := time.Parse("2006-01", p)
	if err != nil {
		return ""
	}
	return t.AddDate(0, n, 0).Format("2006-01")
}

func (s *Service) TaxInDocs(ctx context.Context, cl auth.Claims, pg *Page) (out []TaxInDoc, err error) {
	err = s.co.Do(ctx, cl, "purchase", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT t.id, t.purchase_bill_id, b.number, t.nsfp, t.seller_name, t.seller_npwp,
			to_char(t.doc_date,'YYYY-MM-DD'), t.period, (t.dpp*100)::bigint, (t.ppn*100)::bigint,
			t.creditable, COALESCE(t.b3_reason,''), COALESCE(t.note,''), to_char(b.doc_date,'YYYY-MM-DD'), b.tax_creditable
			FROM tax_in_invoices t JOIN purchase_bills b ON b.id = t.purchase_bill_id WHERE true`,
			"t.period, t.doc_date, t.id", "t.period, b.number, t.nsfp, t.seller_name, t.seller_npwp", true, nil, func(r pgx.CollectableRow) (TaxInDoc, error) {
				var v TaxInDoc
				e := r.Scan(&v.ID, &v.BillID, &v.BillNumber, &v.NSFP, &v.SellerName, &v.SellerNPWP, &v.Date, &v.Period,
					&v.DPP, &v.PPN, &v.Creditable, &v.B3Reason, &v.Note, &v.BillDate, &v.BillCredited)
				return v, e
			},
			func(v TaxInDoc) (string, string, uuid.UUID) { return v.Period, v.Date, v.ID })
		return err
	})
	if out == nil {
		out = []TaxInDoc{}
	}
	return
}

// CreateTaxIn mencatat faktur pajak masukan dari tagihan pembelian ber-PPN. Jumlah (DPP/PPN) disalin
// dari tagihan; masa dikreditkan boleh bulan faktur sampai 3 bulan sesudahnya.
func (s *Service) CreateTaxIn(ctx context.Context, cl auth.Claims, in TaxInInput) (id uuid.UUID, err error) {
	in.NSFP = strings.TrimSpace(in.NSFP)
	in.B3Reason = strings.TrimSpace(in.B3Reason)
	in.Note = strings.TrimSpace(in.Note)
	if !digits17.MatchString(in.NSFP) || len(in.Note) > 500 || in.B3Reason != "" && !b3Reasons[in.B3Reason] {
		return uuid.Nil, ErrInvalid
	}
	err = s.co.Do(ctx, cl, "purchase", "create", func(tx pgx.Tx) error {
		var npwp *string
		var pkp bool
		if err := tx.QueryRow(ctx, `SELECT npwp, is_pkp FROM companies WHERE id=$1`, cl.Company).Scan(&npwp, &pkp); err != nil {
			return err
		}
		if npwp == nil || !pkp {
			return ErrTaxDisabled
		}
		var kind, billDate, sellerName string
		var sellerNPWP *string
		var net, tax Money
		var billCreditable bool
		e := tx.QueryRow(ctx, `SELECT b.kind, to_char(b.doc_date,'YYYY-MM-DD'), (b.net*100)::bigint, (b.tax*100)::bigint, b.tax_creditable,
			p.name, p.npwp FROM purchase_bills b JOIN partners p ON p.id = b.supplier_id WHERE b.id=$1`, in.BillID).
			Scan(&kind, &billDate, &net, &tax, &billCreditable, &sellerName, &sellerNPWP)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		if kind != "bill" || tax == 0 {
			return ErrTaxInNoPPN
		}
		if sellerNPWP == nil {
			return ErrBuyerID // NPWP penjual wajib untuk faktur masukan (16 digit)
		}
		sn := nonDigits.ReplaceAllString(*sellerNPWP, "")
		if len(sn) == 15 {
			sn = "0" + sn
		}
		if !digits16.MatchString(sn) {
			return ErrBuyerID
		}
		d := billDate
		if in.Date != "" {
			t, err := parseDate(in.Date)
			if err != nil {
				return ErrInvalid
			}
			d = t.Format("2006-01-02")
		}
		period := in.Period
		if period == "" {
			period = monthOf(d)
		}
		if !periodRe.MatchString(period) || period < monthOf(billDate) || period > addMonths(monthOf(billDate), 3) {
			return ErrTaxInPeriod
		}
		creditable := billCreditable
		if in.Creditable != nil {
			creditable = *in.Creditable
		}
		if !creditable && in.B3Reason == "" {
			return ErrB3Reason
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tax_in_invoices WHERE purchase_bill_id=$1)`, in.BillID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrTaxInExists
		}
		id = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO tax_in_invoices (id, company_id, purchase_bill_id, nsfp, seller_name, seller_npwp, doc_date, period,
			dpp, ppn, creditable, b3_reason, note, created_by)
			VALUES ($1,$2,$3,$4,$5,$6,$7::date,$8,$9::bigint/100.0,$10::bigint/100.0,$11,$12,$13,$14)`,
			id, cl.Company, in.BillID, in.NSFP, sellerName, sn, d, period, net, tax, creditable, nullable(in.B3Reason), nullable(in.Note), cl.Account); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrNSFPDuplicate
			}
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_in.create", "tax_in_invoice", id.String(),
			map[string]any{"nsfp": in.NSFP, "period": period, "ppn": tax.String(), "creditable": creditable})
	})
	return
}

// UpdateTaxIn memperbaiki NSFP/masa/status kreditabel/alasan B3/catatan; DPP dan PPN tetap dari tagihan.
func (s *Service) UpdateTaxIn(ctx context.Context, cl auth.Claims, id uuid.UUID, in TaxInInput) error {
	in.NSFP = strings.TrimSpace(in.NSFP)
	in.B3Reason = strings.TrimSpace(in.B3Reason)
	in.Note = strings.TrimSpace(in.Note)
	if !digits17.MatchString(in.NSFP) || !periodRe.MatchString(in.Period) || len(in.Note) > 500 ||
		in.B3Reason != "" && !b3Reasons[in.B3Reason] {
		return ErrInvalid
	}
	return s.co.Do(ctx, cl, "purchase", "edit", func(tx pgx.Tx) error {
		var billDate string
		err := tx.QueryRow(ctx, `SELECT to_char(b.doc_date,'YYYY-MM-DD') FROM tax_in_invoices t JOIN purchase_bills b ON b.id = t.purchase_bill_id
			WHERE t.id=$1 FOR UPDATE`, id).Scan(&billDate)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return err
		}
		if in.Period < monthOf(billDate) || in.Period > addMonths(monthOf(billDate), 3) {
			return ErrTaxInPeriod
		}
		creditable := in.Creditable == nil || *in.Creditable
		if !creditable && in.B3Reason == "" {
			return ErrB3Reason
		}
		if _, err := tx.Exec(ctx, `UPDATE tax_in_invoices SET nsfp=$2, period=$3, creditable=$4, b3_reason=$5, note=$6 WHERE id=$1`,
			id, in.NSFP, in.Period, creditable, nullable(in.B3Reason), nullable(in.Note)); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrNSFPDuplicate
			}
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_in.update", "tax_in_invoice", id.String(),
			map[string]any{"period": in.Period, "creditable": creditable})
	})
}

func (s *Service) DeleteTaxIn(ctx context.Context, cl auth.Claims, id uuid.UUID) error {
	return s.co.Do(ctx, cl, "purchase", "delete", func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM tax_in_invoices WHERE id=$1`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_in.delete", "tax_in_invoice", id.String(), map[string]any{})
	})
}

// ---- Nota retur ----

func (s *Service) TaxReturnNotes(ctx context.Context, cl auth.Claims, pg *Page) (out []TaxReturnNote, err error) {
	err = s.co.Do(ctx, cl, "sales", "view", func(tx pgx.Tx) error {
		out, err = listPage(ctx, tx, pg, `SELECT r.id, r.sales_invoice_id, i.number, r.tax_out_invoice_id, COALESCE(d.serial_number,''),
			r.number, to_char(r.doc_date,'YYYY-MM-DD'), (r.dpp*100)::bigint, (r.ppn*100)::bigint
			FROM tax_return_notes r JOIN sales_invoices i ON i.id = r.sales_invoice_id
			LEFT JOIN tax_out_invoices d ON d.id = r.tax_out_invoice_id WHERE true`,
			"r.doc_date, r.number, r.id", "r.number, i.number, d.serial_number", true, nil, func(r pgx.CollectableRow) (TaxReturnNote, error) {
				var v TaxReturnNote
				e := r.Scan(&v.ID, &v.CreditNoteID, &v.CreditNumber, &v.TaxOutID, &v.SerialNumber, &v.Number, &v.Date, &v.DPP, &v.PPN)
				return v, e
			},
			func(v TaxReturnNote) (string, string, uuid.UUID) { return v.Date, v.Number, v.ID })
		return err
	})
	if out == nil {
		out = []TaxReturnNote{}
	}
	return
}

// CreateTaxReturn membuat nota retur dari nota kredit penjualan ber-PPN dan menautkannya ke faktur
// pajak keluaran asal (bila sudah terbit).
func (s *Service) CreateTaxReturn(ctx context.Context, cl auth.Claims, creditNoteID uuid.UUID) (id uuid.UUID, err error) {
	err = s.co.Do(ctx, cl, "sales", "create", func(tx pgx.Tx) error {
		var kind, invDate string
		var net, tax Money
		var refInv *uuid.UUID
		e := tx.QueryRow(ctx, `SELECT kind, to_char(doc_date,'YYYY-MM-DD'), (net*100)::bigint, (tax*100)::bigint, ref_invoice_id
			FROM sales_invoices WHERE id=$1`, creditNoteID).Scan(&kind, &invDate, &net, &tax, &refInv)
		if errors.Is(e, pgx.ErrNoRows) {
			return ErrNotFound
		} else if e != nil {
			return e
		}
		if kind != "credit_note" || tax == 0 || refInv == nil {
			return ErrReturnNoPPN
		}
		var exists bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM tax_return_notes WHERE sales_invoice_id=$1)`, creditNoteID).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return ErrReturnExists
		}
		var taxOutID *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT id FROM tax_out_invoices WHERE sales_invoice_id=$1 AND status IN ('issued','replaced') ORDER BY created_at LIMIT 1`, *refInv).Scan(&taxOutID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		d, err := parseDate(invDate)
		if err != nil {
			return err
		}
		number, err := nextNumber(ctx, tx, cl.Company, "tax_return", d.Year())
		if err != nil {
			return err
		}
		id = uuid.New()
		if _, err := tx.Exec(ctx, `INSERT INTO tax_return_notes (id, company_id, sales_invoice_id, tax_out_invoice_id, number, doc_date, dpp, ppn, created_by)
			VALUES ($1,$2,$3,$4,$5,$6::date,$7::bigint/100.0,$8::bigint/100.0,$9)`,

			id, cl.Company, creditNoteID, taxOutID, number, invDate, net, tax, cl.Account); err != nil {
			if company.IsUniqueViolation(err) {
				return ErrReturnExists
			}
			return err
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "tax_return.create", "tax_return_note", number,
			map[string]any{"id": id, "credit_note": creditNoteID.String(), "ppn": tax.String()})
	})
	return
}

// ---- HTTP ----

func (h *Handler) taxInRoutes(r chi.Router) {
	r.Get("/api/tax/in", h.taxInList)
	r.Post("/api/tax/in", h.createTaxIn)
	r.Put("/api/tax/in/{id}", h.updateTaxIn)
	r.Delete("/api/tax/in/{id}", h.deleteTaxIn)
	r.Get("/api/tax/returns", h.taxReturns)
	r.Post("/api/tax/returns", h.createTaxReturn)
	r.Post("/api/tax/out/{id}/replace", h.replaceTaxOut)
}

func (h *Handler) taxInList(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.TaxInDocs(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"docs": l, "next_cursor": pg.Next})
}

func (h *Handler) createTaxIn(w http.ResponseWriter, r *http.Request) {
	var in TaxInInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateTaxIn(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) updateTaxIn(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in TaxInInput
	if !body(w, r, &in) {
		return
	}
	done(w, h.svc.UpdateTaxIn(r.Context(), claims(r), id, in))
}

func (h *Handler) deleteTaxIn(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	done(w, h.svc.DeleteTaxIn(r.Context(), claims(r), id))
}

func (h *Handler) taxReturns(w http.ResponseWriter, r *http.Request) {
	pg := pageOf(r)
	l, err := h.svc.TaxReturnNotes(r.Context(), claims(r), pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"returns": l, "next_cursor": pg.Next})
}

func (h *Handler) createTaxReturn(w http.ResponseWriter, r *http.Request) {
	var in struct {
		CreditNoteID uuid.UUID `json:"sales_invoice_id"`
	}
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateTaxReturn(r.Context(), claims(r), in.CreditNoteID)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) replaceTaxOut(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Date string `json:"date"`
	}
	if !body(w, r, &in) {
		return
	}
	nid, err := h.svc.ReplaceTaxOut(r.Context(), claims(r), id, in.Date)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": nid})
}
