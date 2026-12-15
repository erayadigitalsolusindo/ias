package ledger

import (
	"net/http"

	"github.com/go-chi/chi/v5"
)

func (h *Handler) bankDetailRoutes(r chi.Router) {
	r.Get("/api/bank-accounts", h.bankAccounts)
	r.Put("/api/bank-accounts/{id}", h.saveBankDetail)
	r.Put("/api/bank-accounts/{id}/opening", h.setOpeningCash)
}

func (h *Handler) bankAccounts(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.BankAccounts(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"accounts": out})
}

func (h *Handler) saveBankDetail(w http.ResponseWriter, r *http.Request) {
	var in BankDetailInput
	if id, ok := pathID(w, r); ok && body(w, r, &in) {
		done(w, h.svc.SaveBankDetail(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) setOpeningCash(w http.ResponseWriter, r *http.Request) {
	var in OpeningCashInput
	if id, ok := pathID(w, r); ok && body(w, r, &in) {
		done(w, h.svc.SetOpeningCash(r.Context(), claims(r), id, in))
	}
}
