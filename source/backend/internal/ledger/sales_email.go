package ledger

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"siak/internal/activity"
	"siak/internal/auth"
)

var ErrMailUnavailable = errors.New("MAIL_UNAVAILABLE")

// EmailInvoice mengirim ringkasan faktur (teks) ke email pelanggan atau alamat `to`.
// shortcut: teks biasa tanpa lampiran PDF (pengirim email belum mendukung lampiran); upgrade bersama pembuat PDF server.
func (s *Service) EmailInvoice(ctx context.Context, cl auth.Claims, id uuid.UUID, to string) error {
	if s.mail == nil {
		return ErrMailUnavailable
	}
	inv, err := s.Invoice(ctx, cl, id)
	if err != nil {
		return err
	}
	var company, custEmail string
	err = s.co.Do(ctx, cl, "sales", "edit", func(tx pgx.Tx) error {
		var e *string
		if err := tx.QueryRow(ctx, `SELECT c.name, p.email FROM companies c, partners p WHERE c.id=$1 AND p.id=$2`, cl.Company, inv.CustomerID).Scan(&company, &e); err != nil {
			return err
		}
		if e != nil {
			custEmail = *e
		}
		return activity.Log(ctx, tx, cl.Company, cl.Account, "sales_invoice.email", "sales_invoice", inv.Number, map[string]any{"id": id})
	})
	if err != nil {
		return err
	}
	if to = strings.TrimSpace(to); to == "" {
		to = custEmail
	}
	if _, e := mail.ParseAddress(to); e != nil || strings.ContainsAny(to, " ,;") {
		return ErrInvalid
	}
	label := map[string]string{"invoice": "Faktur", "credit_note": "Nota kredit"}[inv.Kind]
	var b strings.Builder
	fmt.Fprintf(&b, "%s %s dari %s\r\nPelanggan: %s\r\nTanggal: %s\r\n", label, inv.Number, company, inv.CustomerName, inv.Date)
	if inv.Kind == "invoice" {
		fmt.Fprintf(&b, "Jatuh tempo: %s\r\n", inv.DueDate)
	}
	b.WriteString("\r\n")
	for _, l := range inv.Lines {
		fmt.Fprintf(&b, "- %s: %g x %s, diskon %g%% = %s\r\n", l.Description, l.Qty, l.Price, l.DiscountPct, l.Net)
	}
	fmt.Fprintf(&b, "\r\nSubtotal: %s\r\n", inv.Net)
	if inv.TaxSnapshot != nil {
		fmt.Fprintf(&b, "PPN: %s\r\n", inv.Tax)
	}
	fmt.Fprintf(&b, "Total: %s\r\n", inv.Total)
	return s.mail.Send(ctx, to, label+" "+inv.Number+" - "+company, b.String())
}

func (h *Handler) emailInvoice(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct{ To string }
	if ok && body(w, r, &in) {
		done(w, h.svc.EmailInvoice(r.Context(), claims(r), id, in.To))
	}
}
