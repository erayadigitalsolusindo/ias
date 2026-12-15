package ledger

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func (h *Handler) assetRoutes(r chi.Router) {
	r.Get("/api/assets/settings", h.assetSettings)
	r.Put("/api/assets/settings", h.saveAssetSettings)
	r.Get("/api/assets", h.assets)
	r.Post("/api/assets", h.createAsset)
	r.Put("/api/assets/{id}", h.updateAsset)
	r.Delete("/api/assets/{id}", h.deleteAsset)
	r.Get("/api/assets/from-bill/{id}", h.assetBillCap)
	r.Post("/api/assets/from-bill/{id}", h.assetFromBill)
	r.Post("/api/assets/{id}/dispose", h.disposeAsset)
	r.Delete("/api/assets/{id}/dispose", h.undoDisposal)
	r.Get("/api/assets/depreciation", h.depreciationRuns)
	r.Post("/api/assets/depreciation", h.runDepreciation)
	r.Delete("/api/assets/depreciation/{period}", h.deleteDepreciationRun)
	r.Get("/api/assets/schedule", h.assetSchedule)
	r.Get("/api/assets/register", h.assetRegister)
	r.Get("/api/assets/fiscal-groups", h.fiscalGroups)
	r.Post("/api/assets/fiscal-groups/import", h.importFiscalGroups)
	r.Put("/api/assets/{id}/fiscal", h.setAssetFiscal)
	r.Get("/api/assets/fiscal", h.fiscalReport)
}

func (h *Handler) assetSettings(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.AssetSettings(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) saveAssetSettings(w http.ResponseWriter, r *http.Request) {
	var in AssetSettings
	if body(w, r, &in) {
		done(w, h.svc.SaveAssetSettings(r.Context(), claims(r), in))
	}
}

func (h *Handler) assets(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Assets(r.Context(), claims(r), r.URL.Query().Get("status"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) createAsset(w http.ResponseWriter, r *http.Request) {
	var in AssetInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateAsset(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
}

func (h *Handler) updateAsset(w http.ResponseWriter, r *http.Request) {
	var in AssetInput
	if id, ok := pathID(w, r); ok && body(w, r, &in) {
		done(w, h.svc.UpdateAsset(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) deleteAsset(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteAsset(r.Context(), claims(r), id))
	}
}

func (h *Handler) assetBillCap(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	out, err := h.svc.AssetBillCap(r.Context(), claims(r), id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) assetFromBill(w http.ResponseWriter, r *http.Request) {
	var in AssetInput
	bill, ok := pathID(w, r)
	if !ok || !body(w, r, &in) {
		return
	}
	id, err := h.svc.AssetFromBill(r.Context(), claims(r), bill, in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusCreated, map[string]uuid.UUID{"id": id})
}

func (h *Handler) disposeAsset(w http.ResponseWriter, r *http.Request) {
	var in DisposeInput
	if id, ok := pathID(w, r); ok && body(w, r, &in) {
		done(w, h.svc.DisposeAsset(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) undoDisposal(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.UndoDisposal(r.Context(), claims(r), id))
	}
}

func (h *Handler) depreciationRuns(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.DepreciationRuns(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) runDepreciation(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Through string `json:"through"`
	}
	if !body(w, r, &in) {
		return
	}
	periods, err := h.svc.RunDepreciation(r.Context(), claims(r), in.Through)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, map[string]any{"periods": periods})
}

func (h *Handler) deleteDepreciationRun(w http.ResponseWriter, r *http.Request) {
	done(w, h.svc.DeleteDepreciationRun(r.Context(), claims(r), chi.URLParam(r, "period")))
}

func (h *Handler) assetSchedule(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	var asset *uuid.UUID
	if a := r.URL.Query().Get("asset"); a != "" {
		id, err := uuid.Parse(a)
		if err != nil {
			fail(w, ErrInvalid)
			return
		}
		asset = &id
	}
	out, err := h.svc.AssetSchedule(r.Context(), claims(r), year, asset)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) assetRegister(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.AssetRegister(r.Context(), claims(r), r.URL.Query().Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) fiscalGroups(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.FiscalGroups(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}

func (h *Handler) importFiscalGroups(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Source string           `json:"source"`
		Rows   []FiscalGroupRow `json:"rows"`
	}
	if body(w, r, &in) {
		done(w, h.svc.ImportFiscalGroups(r.Context(), claims(r), in.Source, in.Rows))
	}
}

func (h *Handler) setAssetFiscal(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Group  string `json:"group"`
		Method string `json:"method"`
	}
	if id, ok := pathID(w, r); ok && body(w, r, &in) {
		done(w, h.svc.SetAssetFiscal(r.Context(), claims(r), id, in.Group, in.Method))
	}
}

func (h *Handler) fiscalReport(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(r.URL.Query().Get("year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	out, err := h.svc.FiscalReport(r.Context(), claims(r), year)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, http.StatusOK, out)
}
