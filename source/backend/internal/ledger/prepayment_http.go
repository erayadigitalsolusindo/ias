package ledger

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) prepaymentRoutes(r chi.Router) {
	r.Get("/api/prepayments", h.prepayments)
	r.Post("/api/prepayments", h.createPrepayment)
	r.Delete("/api/prepayments/{id}", h.deletePrepayment)
	r.Post("/api/prepayments/amortization", h.runAmortization)
}

func (h *Handler) prepayments(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Prepayments(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"prepayments": out})
}

func (h *Handler) createPrepayment(w http.ResponseWriter, r *http.Request) {
	var in PrepaymentInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreatePrepayment(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
}

func (h *Handler) deletePrepayment(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeletePrepayment(r.Context(), claims(r), id))
	}
}

func (h *Handler) runAmortization(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Through string `json:"through"`
	}
	if !body(w, r, &in) {
		return
	}
	periods, err := h.svc.RunAmortization(r.Context(), claims(r), in.Through)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"periods": periods})
}
