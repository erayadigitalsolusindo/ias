// Package ledger: bagan akun (COA), periode, dan jurnal manual. Aturan bisnis ada di service Go, bukan trigger.
package ledger

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Kode error domain; dikirim apa adanya ke klien (kunci i18n err.<KODE>).
var (
	ErrInvalid        = errors.New("invalid_input")
	ErrForbidden      = errors.New("forbidden")
	ErrNotFound       = errors.New("not_found")
	ErrConflict       = errors.New("conflict")
	ErrUnbalanced     = errors.New("JOURNAL_UNBALANCED")
	ErrMinLines       = errors.New("JOURNAL_MIN_LINES")
	ErrPeriodClosed   = errors.New("PERIOD_CLOSED")
	ErrNoPeriod       = errors.New("PERIOD_NOT_FOUND")
	ErrAccountInvalid = errors.New("ACCOUNT_INVALID")
	ErrJournalPosted  = errors.New("JOURNAL_POSTED")
	ErrAccountInUse   = errors.New("ACCOUNT_IN_USE")
	ErrCOANotEmpty    = errors.New("COA_NOT_EMPTY")

	ErrRateMissing        = errors.New("FX_RATE_MISSING")
	ErrFXCurrency         = errors.New("FX_CURRENCY_INVALID")
	ErrFXCurrencyMismatch = errors.New("FX_CURRENCY_MISMATCH")
	ErrFXSettings         = errors.New("FX_SETTINGS_INCOMPLETE")

	ErrPeriodOrder     = errors.New("PERIOD_ORDER")
	ErrPeriodDrafts    = errors.New("PERIOD_HAS_DRAFTS")
	ErrAlreadyReversed = errors.New("JOURNAL_ALREADY_REVERSED")
	ErrNotPosted       = errors.New("JOURNAL_NOT_POSTED")
	ErrOpeningPeriod   = errors.New("OPENING_PERIOD_INVALID")

	ErrTaxDocExists  = errors.New("TAX_DOC_EXISTS")
	ErrTaxDocLocked  = errors.New("TAX_DOC_LOCKED")
	ErrTaxDocNoPPN   = errors.New("TAX_DOC_NO_PPN")
	ErrBuyerID       = errors.New("TAX_BUYER_ID")
	ErrNSFPUnusable  = errors.New("NSFP_NOT_AVAILABLE")
	ErrNSFPDuplicate = errors.New("NSFP_DUPLICATE")
	ErrReplaceLocked = errors.New("TAX_REPLACE_LOCKED")
	ErrTaxInExists   = errors.New("TAX_IN_EXISTS")
	ErrTaxInPeriod   = errors.New("TAX_IN_PERIOD")
	ErrTaxInNoPPN    = errors.New("TAX_IN_NO_PPN")
	ErrB3Reason      = errors.New("TAX_IN_B3_REASON")
	ErrReturnExists  = errors.New("TAX_RETURN_EXISTS")
	ErrReturnNoPPN   = errors.New("TAX_RETURN_NO_PPN")

	ErrNoWithholding     = errors.New("WITHHOLDING_NONE")
	ErrSlipExists        = errors.New("WITHHOLDING_SLIP_EXISTS")
	ErrDepositExists     = errors.New("TAX_DEPOSIT_EXISTS")
	ErrWithholdingInDupl = errors.New("WITHHOLDING_IN_EXISTS")
	ErrSlipLink          = errors.New("WITHHOLDING_LINK_INVALID")

	ErrEmployeeExists       = errors.New("PAYROLL_EMPLOYEE_EXISTS")
	ErrTERNotFound          = errors.New("TER_NOT_FOUND")
	ErrTEROverlap           = errors.New("TER_OVERLAP")
	ErrPayrollJournalPosted = errors.New("PAYROLL_JOURNAL_POSTED")
	ErrA1Issued             = errors.New("PAYROLL_A1_ISSUED")
	ErrA1NotReady           = errors.New("A1_NOT_READY")

	ErrAssetSettings      = errors.New("ASSET_SETTINGS_INCOMPLETE")
	ErrAssetLocked        = errors.New("ASSET_LOCKED")
	ErrAssetJournalPosted = errors.New("ASSET_JOURNAL_POSTED")
	ErrAssetOverCap       = errors.New("ASSET_OVER_CAPITALIZED")
	ErrAssetDeprPending   = errors.New("ASSET_DEPR_PENDING")
	ErrAssetDeprAfter     = errors.New("ASSET_DEPR_AFTER")
	ErrAssetRunNotLast    = errors.New("ASSET_RUN_NOT_LAST")
	ErrLoanSettled        = errors.New("LOAN_SETTLED")
)

type Line struct {
	AccountID uuid.UUID `json:"account_id"`
	Debit     Money     `json:"debit"`
	Credit    Money     `json:"credit"`
	Memo      string    `json:"memo"`
	// W36: label pusat biaya/laba; tidak memengaruhi akun maupun saldo.
	CostCenterID *uuid.UUID `json:"cost_center_id,omitempty"`
}

type acctInfo struct {
	Active, IsGroup bool
	Class           string
}

type periodInfo struct {
	ID      uuid.UUID
	Status  string
	MonthNo int
}

// checkPostable applies the posting rules: >= 2 lines, only active ledger (non-group) accounts,
// Σdebit = Σcredit, and an existing open period for the journal date. An opening journal additionally
// must fall in the first period of a fiscal year and touch balance-sheet accounts only. Pure: no DB.
func checkPostable(kind string, lines []Line, accts map[uuid.UUID]acctInfo, p *periodInfo) error {
	if len(lines) < 2 {
		return ErrMinLines
	}
	var d, c Money
	for _, l := range lines {
		a, ok := accts[l.AccountID]
		if !ok || !a.Active || a.IsGroup || kind == "opening" && !balanceSheet(a.Class) {
			return ErrAccountInvalid
		}
		d, c = d+l.Debit, c+l.Credit
	}
	if d != c {
		return ErrUnbalanced
	}
	if p == nil {
		return ErrNoPeriod
	}
	if p.Status != "open" {
		return ErrPeriodClosed
	}
	if kind == "opening" && p.MonthNo != 1 {
		return ErrOpeningPeriod
	}
	return nil
}

func balanceSheet(class string) bool {
	return class == "asset" || class == "liability" || class == "equity"
}

// checkClose: a period closes only when it is open, the previous period (if any) is already closed
// and no draft journal is dated inside it. prev = status of the immediately preceding period, nil if none.
func checkClose(status string, prev *string, drafts int) error {
	switch {
	case status != "open":
		return ErrConflict
	case prev != nil && *prev != "closed":
		return ErrPeriodOrder
	case drafts > 0:
		return ErrPeriodDrafts
	}
	return nil
}

// checkReopen: only a closed period that is the latest closed one (no later period is closed) reopens.
func checkReopen(status string, laterClosed bool) error {
	switch {
	case status != "closed":
		return ErrConflict
	case laterClosed:
		return ErrPeriodOrder
	}
	return nil
}

// reverseLines swaps debit and credit of every line.
func reverseLines(lines []Line) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		out[i] = Line{AccountID: l.AccountID, Debit: l.Credit, Credit: l.Debit, Memo: l.Memo, CostCenterID: l.CostCenterID}
	}
	return out
}

// checkLines validates the shape of draft lines (each line exactly one positive side).
func checkLines(lines []Line) error {
	for _, l := range lines {
		if l.AccountID == uuid.Nil || l.Debit < 0 || l.Credit < 0 || (l.Debit > 0) == (l.Credit > 0) || len(l.Memo) > 500 {
			return ErrInvalid
		}
	}
	return nil
}

// Normal balance derived from class.
func NormalBalance(class string) string {
	switch class {
	case "asset", "cogs", "expense", "other_expense":
		return "debit"
	}
	return "credit"
}

var Classes = []string{"asset", "liability", "equity", "revenue", "cogs", "expense", "other_revenue", "other_expense"}

func validClass(c string) bool {
	for _, x := range Classes {
		if x == c {
			return true
		}
	}
	return false
}

func parseDate(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }

// domainErrs adalah galat aturan bisnis: dikirim sebagai HTTP 422 dengan kodenya (kunci i18n err.<KODE>).
var domainErrs = []error{ErrUnbalanced, ErrMinLines, ErrPeriodClosed, ErrNoPeriod, ErrAccountInvalid, ErrJournalPosted, ErrAccountInUse,
	ErrCOANotEmpty, ErrPeriodOrder, ErrPeriodDrafts, ErrAlreadyReversed, ErrNotPosted, ErrOpeningPeriod,
	ErrClosingNothing, ErrClosingStale, ErrEquityAccount, ErrImportTooLarge, ErrImportTooManyRows, ErrImportEmpty, ErrImportHeader, ErrImportInvalidRows, ErrInUse, ErrTaxDisabled, ErrSalesSettings, ErrNoTaxCode, ErrOverAllocated, ErrQuoteLocked, ErrMailUnavailable, ErrPurchaseSettings, ErrOrderLocked,
	ErrStockInsufficient, ErrWarehouseRequired, ErrStockReturn, ErrStockItem, ErrBOMEmpty, ErrBatchRequired, ErrBatchInsufficient, ErrInventorySettings,
	ErrRateMissing, ErrFXCurrency, ErrFXCurrencyMismatch, ErrFXSettings,
	ErrTaxDocExists, ErrTaxDocLocked, ErrTaxDocNoPPN, ErrBuyerID, ErrNSFPUnusable, ErrNSFPDuplicate,
	ErrReplaceLocked, ErrTaxInExists, ErrTaxInPeriod, ErrTaxInNoPPN, ErrB3Reason, ErrReturnExists, ErrReturnNoPPN,
	ErrNoWithholding, ErrSlipExists, ErrDepositExists, ErrWithholdingInDupl, ErrSlipLink,
	ErrEmployeeExists, ErrTERNotFound, ErrTEROverlap, ErrPayrollJournalPosted, ErrA1Issued, ErrA1NotReady,
	ErrAssetSettings, ErrAssetLocked, ErrAssetJournalPosted, ErrAssetOverCap, ErrAssetDeprPending, ErrAssetDeprAfter, ErrAssetRunNotLast, ErrFiscalGroup, ErrLoanSettled}

func isDomain(err error) bool {
	for _, e := range domainErrs {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}
