package ledger

import (
	"github.com/go-chi/chi/v5"
	"net/http"
	"strconv"

	"github.com/google/uuid"
)

func (h *Handler) closeYear(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(chi.URLParam(r, "year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	var in struct {
		RetainedAccountID *uuid.UUID `json:"retained_account_id"`
	}
	if r.ContentLength != 0 && !body(w, r, &in) {
		return
	}
	id, err := h.svc.CloseYear(r.Context(), claims(r), year, in.RetainedAccountID)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) shareholders(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Shareholders(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"shareholders": l})
}

func (h *Handler) createShareholder(w http.ResponseWriter, r *http.Request) {
	var in ShareholderInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateShareholder(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) updateShareholder(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in ShareholderInput
	if ok && body(w, r, &in) {
		done(w, h.svc.UpdateShareholder(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) equityLedger(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.EquityLedger(r.Context(), claims(r), r.URL.Query().Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, l)
}

func (h *Handler) equityEntry(w http.ResponseWriter, r *http.Request) {
	var in EquityEntryInput
	if !body(w, r, &in) {
		return
	}
	no, err := h.svc.EquityEntry(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"number": no})
}
