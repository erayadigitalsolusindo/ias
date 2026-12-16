package ledger

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// optID = id dari path bila ada (PUT), nil untuk POST.
func optID(w http.ResponseWriter, r *http.Request) (*uuid.UUID, bool) {
	if chi.URLParam(r, "id") == "" {
		return nil, true
	}
	id, ok := pathID(w, r)
	return &id, ok
}

func created(w http.ResponseWriter, id uuid.UUID, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"id": id})
}

func (h *Handler) units(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Units(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"units": l})
}

func (h *Handler) saveUnit(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in UnitInput
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveUnit(r.Context(), claims(r), id, in)
		created(w, nid, err)
	}
}

func (h *Handler) deleteUnit(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteUnit(r.Context(), claims(r), id))
	}
}

func (h *Handler) categories(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Categories(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"categories": l})
}

func (h *Handler) saveCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in struct{ Name string }
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveCategory(r.Context(), claims(r), id, in.Name)
		created(w, nid, err)
	}
}

func (h *Handler) deleteCategory(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteCategory(r.Context(), claims(r), id))
	}
}

func (h *Handler) items(w http.ResponseWriter, r *http.Request) {
	f, err := masterFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	f.Track = r.URL.Query().Get("track") == "true"
	pg := masterPage(r)
	l, err := h.svc.Items(r.Context(), claims(r), f, pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"items": l, "next_cursor": pg.Next})
}

func (h *Handler) saveItem(w http.ResponseWriter, r *http.Request) {
	id, ok := optID(w, r)
	var in ItemInput
	if ok && body(w, r, &in) {
		nid, err := h.svc.SaveItem(r.Context(), claims(r), id, in)
		created(w, nid, err)
	}
}

func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteItem(r.Context(), claims(r), id))
	}
}

func (h *Handler) deleteShareholder(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteShareholder(r.Context(), claims(r), id))
	}
}

func (h *Handler) taxProfile(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.TaxProfile(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, p)
}

func (h *Handler) saveTaxProfile(w http.ResponseWriter, r *http.Request) {
	var in TaxProfileInput
	if body(w, r, &in) {
		done(w, h.svc.SaveTaxProfile(r.Context(), claims(r), in))
	}
}

func (h *Handler) taxRef(w http.ResponseWriter, r *http.Request) {
	rules, codes, err := h.svc.TaxRef(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"rules": rules, "codes": codes})
}

func (h *Handler) numbering(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Numbering(r.Context(), claims(r), time.Now().Year())
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"numbering": l})
}

func (h *Handler) setNumbering(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DocType string `json:"doc_type"`
		Prefix  string `json:"prefix"`
	}
	if body(w, r, &in) {
		done(w, h.svc.SetNumbering(r.Context(), claims(r), in.DocType, in.Prefix, time.Now().Year()))
	}
}
