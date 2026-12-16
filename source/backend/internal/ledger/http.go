package ledger

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"siak/internal/auth"
	"siak/internal/company"
)

type Handler struct {
	svc  *Service
	auth *auth.Handler
}

func NewHandler(svc *Service, a *auth.Handler) *Handler { return &Handler{svc: svc, auth: a} }

// APIRoutes: subset untuk kunci API (/api/v1). need(scope) = middleware yang memverifikasi kunci dan scope kasar;
// izin halus per modul tetap diperiksa company.Do dari Claims.Scopes.
func (h *Handler) APIRoutes(r chi.Router, need func(scope string) func(http.Handler) http.Handler) {
	r.With(need("master:read")).Get("/api/v1/accounts", h.accounts)
	r.With(need("master:read")).Get("/api/v1/items", h.items)
	r.With(need("sales:read")).Get("/api/v1/partners", h.partners)
	r.With(need("sales:write"), h.svc.co.Idempotent).Post("/api/v1/partners", h.createPartner)
	r.With(need("sales:read")).Get("/api/v1/invoices", h.invoices)
	r.With(need("sales:read")).Get("/api/v1/invoices/{id}", h.getInvoice)
	r.With(need("sales:write"), h.svc.co.Idempotent).Post("/api/v1/invoices", h.createInvoice)
	r.With(need("sales:read")).Get("/api/v1/receipts", h.receipts)
	r.With(need("sales:write"), h.svc.co.Idempotent).Post("/api/v1/receipts", h.createReceipt)
	r.With(need("sales:read")).Get("/api/v1/quotes", h.quotes)
	r.With(need("journal:read")).Get("/api/v1/journals", h.journals)
	r.With(need("purchase:read")).Get("/api/v1/purchase/orders", h.orders)
	r.With(need("purchase:read")).Get("/api/v1/purchase/bills", h.bills)
	r.With(need("banking:read")).Get("/api/v1/banking/accounts", h.cashAccounts)
	r.With(need("reports:read")).Get("/api/v1/reports/trial-balance", h.trialBalance)
	r.With(need("reports:read")).Get("/api/v1/reports/income", h.income)
	r.With(need("reports:read")).Get("/api/v1/reports/balance-sheet", h.balanceSheet)
	r.With(need("reports:read")).Get("/api/v1/reports/cash-flow", h.cashFlow)
}

func (h *Handler) Routes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(h.auth.RequireAuth, h.svc.co.Idempotent)
		r.Get("/api/accounts", h.accounts)
		r.Post("/api/accounts", h.createAccount)
		r.Put("/api/accounts/{id}", h.updateAccount)
		r.Delete("/api/accounts/{id}", h.deleteAccount)
		r.Post("/api/accounts/template", h.template)
		r.Get("/api/accounts/templates", h.coaTemplates)
		r.Post("/api/accounts/templates", h.saveCOATemplate)
		r.Delete("/api/accounts/templates/{id}", h.deleteCOATemplate)
		r.Post("/api/accounts/templates/{id}/apply", h.applyCOATemplate)
		r.Get("/api/company/clear", h.clearPreview)
		r.Post("/api/company/clear/{module}", h.clearModule)
		r.Get("/api/partners", h.partners)
		r.Post("/api/partners", h.createPartner)
		r.Put("/api/partners/{id}", h.updatePartner)
		r.Delete("/api/partners/{id}", h.deletePartner)
		r.Post("/api/import/preview", h.importPreview)
		r.Post("/api/import/commit", h.importCommit)
		r.Get("/api/import/template", h.importTemplate)
		r.Get("/api/periods", h.periods)
		r.Post("/api/periods", h.genPeriods)
		r.Get("/api/journals", h.journals)
		r.Post("/api/journals", h.createJournal)
		r.Get("/api/journals/{id}", h.getJournal)
		r.Put("/api/journals/{id}", h.updateJournal)
		r.Delete("/api/journals/{id}", h.deleteJournal)
		r.Post("/api/journals/{id}/post", h.postJournal)
		r.Post("/api/journals/{id}/reverse", h.reverseJournal)
		r.Post("/api/journals/post-bulk", h.postBulk)
		r.Get("/api/journal-templates", h.templates)
		r.Post("/api/journal-templates", h.createTemplate)
		r.Delete("/api/journal-templates/{id}", h.deleteTemplate)
		r.Get("/api/opening/{year}", h.opening)
		r.Put("/api/opening", h.saveOpening)
		r.Post("/api/closing/{year}", h.closeYear)
		r.Get("/api/shareholders", h.shareholders)
		r.Post("/api/shareholders", h.createShareholder)
		r.Put("/api/shareholders/{id}", h.updateShareholder)
		r.Get("/api/equity/ledger", h.equityLedger)
		r.Post("/api/equity/entries", h.equityEntry)
		r.Delete("/api/shareholders/{id}", h.deleteShareholder)
		r.Get("/api/units", h.units)
		r.Post("/api/units", h.saveUnit)
		r.Put("/api/units/{id}", h.saveUnit)
		r.Delete("/api/units/{id}", h.deleteUnit)
		r.Get("/api/item-categories", h.categories)
		r.Post("/api/item-categories", h.saveCategory)
		r.Put("/api/item-categories/{id}", h.saveCategory)
		r.Delete("/api/item-categories/{id}", h.deleteCategory)
		r.Get("/api/items", h.items)
		r.Post("/api/items", h.saveItem)
		r.Put("/api/items/{id}", h.saveItem)
		r.Delete("/api/items/{id}", h.deleteItem)
		r.Get("/api/tax/profile", h.taxProfile)
		r.Put("/api/tax/profile", h.saveTaxProfile)
		r.Get("/api/tax/reference", h.taxRef)
		r.Get("/api/settings/numbering", h.numbering)
		r.Put("/api/settings/numbering", h.setNumbering)
		r.Post("/api/periods/{id}/close", h.closePeriod)
		r.Post("/api/periods/{id}/reopen", h.reopenPeriod)
		r.Get("/api/settings/journal-prefix", h.getPrefix)
		r.Put("/api/settings/journal-prefix", h.setPrefix)
		r.Get("/api/banking/accounts", h.cashAccounts)
		r.Post("/api/banking/receipt", h.receipt)
		r.Post("/api/banking/payment", h.payment)
		r.Post("/api/banking/transfer", h.transfer)
		r.Get("/api/banking/reconcile", h.reconcile)
		r.Post("/api/banking/reconcile", h.saveReconcile)
		r.Get("/api/banking/statements", h.statements)
		r.Get("/api/reports/journal", h.reportJournal)
		r.Get("/api/reports/trial-balance", h.trialBalance)
		r.Get("/api/reports/ledger", h.ledger)
		r.Get("/api/reports/income", h.income)
		r.Get("/api/reports/balance-sheet", h.balanceSheet)
		r.Get("/api/reports/cash-flow", h.cashFlow)
		h.salesRoutes(r)
		h.purchaseRoutes(r)
		h.stockRoutes(r)
		h.inventoryExtraRoutes(r)
		h.taxOutRoutes(r)
		h.taxInRoutes(r)
		h.w24Routes(r)
		h.assetRoutes(r)
		h.prepaymentRoutes(r)
		h.bankDetailRoutes(r)
		h.w36Routes(r)
		h.reportsOpsRoutes(r)
	r.Get("/api/tax/spt", h.sptReport)
	r.Get("/api/tax/coretax/check", h.coretaxCheck)
	r.Get("/api/tax/coretax/export", h.coretaxExport)
	r.Get("/api/tax/coretax/results", h.coretaxResults)
	r.Get("/api/tax/coretax/preflight", h.coretaxPreflight)
	r.Post("/api/tax/coretax/import", h.coretaxImport)
	r.Get("/api/payroll/employees", h.payrollEmployees)
	r.Post("/api/payroll/employees", h.savePayrollEmployee)
	r.Put("/api/payroll/employees/{id}", h.updatePayrollEmployee)
	r.Delete("/api/payroll/employees/{id}", h.deletePayrollEmployee)
	r.Get("/api/payroll/ter", h.payrollTER)
	r.Post("/api/payroll/ter/import", h.payrollTERImport)
	r.Get("/api/payroll/ter/template", h.payrollTERTemplate)
	r.Get("/api/payroll/ter/status", h.payrollTERStatus)
	r.Post("/api/payroll/ter/verify", h.payrollTERVerify)
	r.Get("/api/payroll/runs", h.payrollRuns)
	r.Get("/api/payroll/run", h.payrollRun)
	r.Post("/api/payroll/runs", h.savePayrollRun)
	r.Get("/api/payroll/settings", h.payrollSettings)
	r.Put("/api/payroll/settings", h.savePayrollSettings)
	r.Get("/api/payroll/honoraria", h.payrollHonoraria)
	r.Post("/api/payroll/honoraria", h.savePayrollHonorarium)
	r.Delete("/api/payroll/honoraria/{id}", h.deletePayrollHonorarium)
	r.Get("/api/payroll/pph26", h.payrollPPH26)
	r.Post("/api/payroll/pph26", h.savePayrollPPH26)
	r.Delete("/api/payroll/pph26/{id}", h.deletePayrollPPH26)
	r.Get("/api/payroll/a1", h.payrollA1)
	r.Post("/api/payroll/a1", h.issuePayrollA1)
	r.Delete("/api/payroll/a1/{id}", h.deletePayrollA1)
	r.Get("/api/tax/calendar", h.taxCalendar)
	r.Get("/api/tax/compliance", h.taxCompliance)
	r.Get("/api/tax/umkm", h.taxUMKM)
		h.w20Routes(r)
		h.fxReportRoutes(r)
	})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// ErrStatus maps domain errors to status + error code (the code is the i18n key suffix).
func ErrStatus(err error) (int, string) {
	code, msg := http.StatusInternalServerError, "server_error"
	switch {
	case errors.Is(err, ErrInvalid):
		code, msg = http.StatusBadRequest, "invalid_input"
	case errors.Is(err, ErrForbidden), errors.Is(err, company.ErrForbidden):
		code, msg = http.StatusForbidden, "forbidden"
	case errors.Is(err, company.ErrSuspended):
		code, msg = http.StatusForbidden, "COMPANY_SUSPENDED"
	case errors.Is(err, ErrNotFound):
		code, msg = http.StatusNotFound, "not_found"
	case errors.Is(err, company.ErrNoCompany):
		code, msg = http.StatusConflict, "no_company"
	case isDomain(err):
		code, msg = http.StatusUnprocessableEntity, err.Error()
	case errors.Is(err, ErrConflict), errors.Is(err, company.ErrConflict), company.IsUniqueViolation(err):
		code, msg = http.StatusConflict, "conflict"
	default:
		slog.Error("ledger", "err", err)
	}
	return code, msg
}

func fail(w http.ResponseWriter, err error) {
	code, msg := ErrStatus(err)
	write(w, code, map[string]string{"error": msg})
}

func body(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		fail(w, ErrInvalid)
		return false
	}
	return true
}

func claims(r *http.Request) auth.Claims { return auth.FromContext(r.Context()) }

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		fail(w, ErrInvalid)
	}
	return id, err == nil
}

func done(w http.ResponseWriter, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) coaTemplates(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.COATemplates(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"templates": l})
}

func (h *Handler) saveCOATemplate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.SaveCOATemplate(r.Context(), claims(r), in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) deleteCOATemplate(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteCOATemplate(r.Context(), claims(r), id))
	}
}

func (h *Handler) applyCOATemplate(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.ApplyCOATemplate(r.Context(), claims(r), id))
	}
}

func (h *Handler) clearPreview(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.ClearPreview(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"modules": l})
}

func (h *Handler) clearModule(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConfirmName string `json:"confirm_name"`
	}
	if body(w, r, &in) {
		done(w, h.svc.ClearModule(r.Context(), claims(r), chi.URLParam(r, "module"), in.ConfirmName))
	}
}

func (h *Handler) accounts(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Accounts(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"accounts": l})
}

func (h *Handler) createAccount(w http.ResponseWriter, r *http.Request) {
	var in AccountInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateAccount(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) updateAccount(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in AccountInput
	if ok && body(w, r, &in) {
		done(w, h.svc.UpdateAccount(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteAccount(r.Context(), claims(r), id))
	}
}

func (h *Handler) partners(w http.ResponseWriter, r *http.Request) {
	f, err := masterFilter(r)
	if err != nil {
		fail(w, err)
		return
	}
	pg := masterPage(r)
	l, err := h.svc.Partners(r.Context(), claims(r), r.URL.Query().Get("kind"), f, pg)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"partners": l, "next_cursor": pg.Next})
}

func (h *Handler) createPartner(w http.ResponseWriter, r *http.Request) {
	var in PartnerInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreatePartner(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) updatePartner(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in PartnerInput
	if ok && body(w, r, &in) {
		done(w, h.svc.UpdatePartner(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) deletePartner(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeletePartner(r.Context(), claims(r), id))
	}
}

func (h *Handler) importPreview(w http.ResponseWriter, r *http.Request) {
	var in ImportInput
	if !body(w, r, &in) {
		return
	}
	p, err := h.svc.PreviewImport(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, p)
}

func (h *Handler) importCommit(w http.ResponseWriter, r *http.Request) {
	var in ImportInput
	if !body(w, r, &in) {
		return
	}
	n, issues, err := h.svc.CommitImport(r.Context(), claims(r), in)
	if len(issues) > 0 {
		write(w, 422, map[string]any{"error": "IMPORT_INVALID_ROWS", "rows": issues})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"created": n})
}

func (h *Handler) importTemplate(w http.ResponseWriter, r *http.Request) {
	typ := r.URL.Query().Get("type")
	b, err := h.svc.ImportTemplate(typ)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"type": typ, "filename": "templat-" + typ + ".csv", "content": string(b)})
}

func (h *Handler) template(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Template string `json:"template"`
	}
	if body(w, r, &in) {
		done(w, h.svc.ApplyTemplate(r.Context(), claims(r), in.Template))
	}
}

func (h *Handler) periods(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Periods(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"periods": l})
}

func (h *Handler) genPeriods(w http.ResponseWriter, r *http.Request) {
	var in struct {
		FiscalYear int `json:"fiscal_year"`
	}
	if body(w, r, &in) {
		done(w, h.svc.GeneratePeriods(r.Context(), claims(r), in.FiscalYear))
	}
}

func (h *Handler) journals(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	n, _ := strconv.Atoi(q.Get("limit"))
	l, next, err := h.svc.ListJournals(r.Context(), claims(r), JournalFilter{Status: q.Get("status"), Q: q.Get("q"), From: q.Get("from"), To: q.Get("to"), Cursor: q.Get("cursor"), Limit: n})
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"journals": l, "next_cursor": next})
}

func (h *Handler) createJournal(w http.ResponseWriter, r *http.Request) {
	var in JournalInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateJournal(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) getJournal(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		j, err := h.svc.GetJournal(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, j)
	}
}

func (h *Handler) updateJournal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in JournalInput
	if ok && body(w, r, &in) {
		done(w, h.svc.UpdateJournal(r.Context(), claims(r), id, in))
	}
}

func (h *Handler) deleteJournal(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteJournal(r.Context(), claims(r), id))
	}
}

func (h *Handler) postJournal(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		no, err := h.svc.PostJournal(r.Context(), claims(r), id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, map[string]string{"number": no})
	}
}

func (h *Handler) reverseJournal(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Date string `json:"date"`
	}
	if ok && body(w, r, &in) {
		nid, err := h.svc.ReverseJournal(r.Context(), claims(r), id, in.Date)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 201, map[string]any{"id": nid})
	}
}

func (h *Handler) postBulk(w http.ResponseWriter, r *http.Request) {
	var in struct {
		IDs []uuid.UUID `json:"ids"`
	}
	if !body(w, r, &in) {
		return
	}
	res, err := h.svc.PostBulk(r.Context(), claims(r), in.IDs)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"results": res})
}

func (h *Handler) templates(w http.ResponseWriter, r *http.Request) {
	l, err := h.svc.Templates(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"templates": l})
}

func (h *Handler) createTemplate(w http.ResponseWriter, r *http.Request) {
	var in TemplateInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.CreateTemplate(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]any{"id": id})
}

func (h *Handler) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.DeleteTemplate(r.Context(), claims(r), id))
	}
}

func (h *Handler) opening(w http.ResponseWriter, r *http.Request) {
	year, err := strconv.Atoi(chi.URLParam(r, "year"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	j, err := h.svc.GetOpening(r.Context(), claims(r), year)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"journal": j})
}

func (h *Handler) saveOpening(w http.ResponseWriter, r *http.Request) {
	var in JournalInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.SaveOpening(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"id": id})
}

func (h *Handler) closePeriod(w http.ResponseWriter, r *http.Request) {
	if id, ok := pathID(w, r); ok {
		done(w, h.svc.ClosePeriod(r.Context(), claims(r), id))
	}
}

func (h *Handler) reopenPeriod(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	var in struct {
		Reason string `json:"reason"`
	}
	if ok && body(w, r, &in) {
		done(w, h.svc.ReopenPeriod(r.Context(), claims(r), id, in.Reason))
	}
}

func (h *Handler) getPrefix(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.JournalPrefix(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]string{"prefix": p})
}

func (h *Handler) reportJournal(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, next, err := h.svc.JournalReport(r.Context(), claims(r), q.Get("from"), q.Get("to"), q.Get("cursor"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"journals": l, "next_cursor": next})
}

func (h *Handler) trialBalance(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	tb, err := h.svc.TrialBalance(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, tb)
}

func (h *Handler) reconcile(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	account, err := uuid.Parse(q.Get("account_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	st, err := h.svc.Reconciliation(r.Context(), claims(r), account, q.Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, st)
}

func (h *Handler) saveReconcile(w http.ResponseWriter, r *http.Request) {
	var in ReconInput
	if !body(w, r, &in) {
		return
	}
	id, err := h.svc.SaveReconciliation(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"id": id})
}

func (h *Handler) statements(w http.ResponseWriter, r *http.Request) {
	account, err := uuid.Parse(r.URL.Query().Get("account_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	list, err := h.svc.Statements(r.Context(), claims(r), account)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"statements": list})
}

func (h *Handler) cashAccounts(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.CashAccounts(r.Context(), claims(r))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, map[string]any{"accounts": list})
}

func (h *Handler) receipt(w http.ResponseWriter, r *http.Request) {
	var in BankEntryInput
	if !body(w, r, &in) {
		return
	}
	number, err := h.svc.Receipt(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]string{"number": number})
}

func (h *Handler) payment(w http.ResponseWriter, r *http.Request) {
	var in BankEntryInput
	if !body(w, r, &in) {
		return
	}
	number, err := h.svc.Payment(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]string{"number": number})
}

func (h *Handler) transfer(w http.ResponseWriter, r *http.Request) {
	var in TransferInput
	if !body(w, r, &in) {
		return
	}
	number, err := h.svc.Transfer(r.Context(), claims(r), in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, map[string]string{"number": number})
}

func (h *Handler) cashFlow(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	st, err := h.svc.CashFlow(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, st)
}

func (h *Handler) balanceSheet(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.BalanceSheet(r.Context(), claims(r), r.URL.Query().Get("as_of"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, st)
}

func (h *Handler) income(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	st, err := h.svc.IncomeStatement(r.Context(), claims(r), q.Get("from"), q.Get("to"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, st)
}

func (h *Handler) ledger(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	id, err := uuid.Parse(q.Get("account_id"))
	if err != nil {
		fail(w, ErrInvalid)
		return
	}
	l, err := h.svc.GeneralLedger(r.Context(), claims(r), id, q.Get("from"), q.Get("to"), q.Get("cursor"))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, l)
}

func (h *Handler) setPrefix(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Prefix string `json:"prefix"`
	}
	if body(w, r, &in) {
		done(w, h.svc.SetJournalPrefix(r.Context(), claims(r), in.Prefix))
	}
}
