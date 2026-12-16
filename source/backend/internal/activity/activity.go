// Package activity menulis log aktivitas append-only di transaksi pemanggil (NFR-07).
package activity

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Log wajib dipanggil dengan tx dari db.WithCompany agar RLS dan atomisitas berlaku.
func Log(ctx context.Context, tx pgx.Tx, companyID, accountID uuid.UUID, action, entity, entityID string, detail any) error {
	d, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	var acct *uuid.UUID
	if accountID != uuid.Nil {
		acct = &accountID
	}
	_, err = tx.Exec(ctx, `INSERT INTO activity_log (company_id, account_id, action, entity, entity_id, detail) VALUES ($1,$2,$3,$4,$5,$6)`,
		companyID, acct, action, entity, entityID, d)
	if err != nil {
		return err
	}
	return emit(ctx, tx, companyID, action, entity, entityID, d)
}

// webhookEvents: aksi log yang juga menjadi peristiwa webhook (FR-API-02). Satu tempat, jadi alur bisnis tak perlu diubah.
// Sengaja tidak ada: pengguna/izin/kunci API, pengaturan, laporan tersimpan, dan slip pajak per orang (data pribadi).
// Nama dan keterangannya di web: EVENT_GROUPS (apidocs.text.ts); uji web memastikan keduanya sama.
// Aksi yang entity_id-nya nomor/kode wajib menaruh uuid objek di detail "id".
var webhookEvents = map[string]string{
	"journal.create":         "journal.created",
	"journal.opening":        "journal.created",
	"journal.closing":        "journal.created",
	"journal.update":         "journal.updated",
	"journal.opening_update": "journal.updated",
	"journal.delete":         "journal.deleted",
	"journal.post":           "journal.posted",
	"journal.reverse":        "journal.reversed",

	"sales_invoice.create":     "invoice.created",
	"sales_credit_note.create": "credit_note.created",
	"sales_receipt.create":     "payment.received",
	"sales_receipt.apply":      "payment.applied",
	"sales_invoice.email":      "invoice.emailed",
	"sales_quote.create":       "quote.created",
	"sales_quote.edit":         "quote.updated",
	"sales_quote.status":       "quote.updated",

	"purchase_order.create":      "purchase_order.created",
	"purchase_order.edit":        "purchase_order.updated",
	"purchase_order.status":      "purchase_order.updated",
	"purchase_bill.create":       "bill.created",
	"purchase_debit_note.create": "debit_note.created",
	"purchase_payment.create":    "bill_payment.created",
	"purchase_payment.apply":     "bill_payment.applied",
	"purchase_expense.create":    "expense.created",

	"partner.create": "partner.created",
	"partner.update": "partner.updated",
	"partner.delete": "partner.deleted",
	"item.create":    "item.created",
	"item.edit":      "item.updated",
	"item.units":     "item.updated",
	"item.bom":       "item.updated",
	"item.delete":    "item.deleted",
	"account.create": "account.created",
	"account.update": "account.updated",
	"account.delete": "account.deleted",
	"bank.detail":    "account.updated",
	"coa.template":   "coa.applied",

	"cost_center.create": "cost_center.created",
	"cost_center.update": "cost_center.updated",
	"cost_center.delete": "cost_center.deleted",
	"warehouse.create":   "warehouse.created",
	"warehouse.edit":     "warehouse.updated",
	"warehouse.delete":   "warehouse.deleted",

	"banking.receipt":   "bank_transaction.created",
	"banking.payment":   "bank_transaction.created",
	"banking.transfer":  "bank_transaction.created",
	"banking.reconcile": "bank.reconciled",

	"stock_adjustment.create":     "stock_document.created",
	"stock_opname.create":         "stock_document.created",
	"stock_transfer.create":       "stock_document.created",
	"stock_assembly.create":       "stock_document.created",
	"stock_consign_in.create":     "stock_document.created",
	"stock_consign_return.create": "stock_document.created",
	"stock_owner_receipt.create":  "stock_document.created",
	"consign_payment.create":      "consignment_payment.created",

	"asset.create":            "asset.created",
	"asset.update":            "asset.updated",
	"asset.delete":            "asset.deleted",
	"asset.dispose":           "asset.disposed",
	"asset.undispose":         "asset.disposal_canceled",
	"asset.depreciate":        "asset.depreciated",
	"asset.depreciate_delete": "asset.depreciation_deleted",
	"prepayment.create":       "prepayment.created",
	"prepayment.delete":       "prepayment.deleted",
	"prepayment.amortize":     "prepayment.amortized",

	"equity.capital":    "equity.recorded",
	"equity.draw":       "equity.recorded",
	"equity.dividend":   "equity.recorded",
	"equity.loan_in":    "equity.recorded",
	"equity.loan_repay": "equity.recorded",
	"loan.create":       "loan.created",
	"loan.pay":          "loan.paid",

	"tax_out.create":        "tax_invoice.created",
	"tax_out.update":        "tax_invoice.updated",
	"tax_out.issue":         "tax_invoice.issued",
	"tax_out.cancel":        "tax_invoice.canceled",
	"tax_out.replace":       "tax_invoice.replaced",
	"tax_in.create":         "input_tax_invoice.created",
	"tax_in.update":         "input_tax_invoice.updated",
	"tax_in.delete":         "input_tax_invoice.deleted",
	"tax_return.create":     "tax_return.created",
	"withholding.create":    "withholding.created",
	"withholding.generate":  "withholding.created",
	"withholding_in.create": "withholding_credit.created",
	"withholding_in.delete": "withholding_credit.deleted",
	"tax_deposit.create":    "tax_deposit.created",
	"tax_deposit.link":      "tax_deposit.updated",
	"tax_deposit.unlink":    "tax_deposit.updated",
	"tax_deposit.delete":    "tax_deposit.deleted",
	"payroll.run":           "payroll.processed",

	"fx.rate":        "fx_rate.updated",
	"fx.rate.import": "fx_rate.updated",
	"fx.revalue":     "fx.revalued",

	"company.delete": "company.deleted",

	"period.close":  "period.closed",
	"period.reopen": "period.reopened",
}

// WebhookEvents: nama peristiwa yang bisa dilanggani, urut abjad.
func WebhookEvents() []string {
	return slices.Compact(slices.Sorted(maps.Values(webhookEvents)))
}

// emit menulis outbox pengiriman di transaksi yang sama; worker (paket integration) yang mengirim.
func emit(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, action, entity, entityID string, detail []byte) error {
	ev, ok := webhookEvents[action]
	if !ok {
		return nil
	}
	d := map[string]any{}
	if err := json.Unmarshal(detail, &d); err != nil {
		return err
	}
	if d == nil { // detail kosong (null)
		d = map[string]any{}
	}
	// detail.id = uuid objeknya; entity_id bisa berupa nomor, kode, atau masa (proses massal: tanpa detail.id).
	if _, ok := d["id"]; !ok && uuid.Validate(entityID) == nil {
		d["id"] = entityID
	}
	if _, ok := d["source"]; !ok && entity == "journal" { // jurnal kiriman API: sertakan rujukan milik pengirim
		// Jurnal pembalik memakai nama lain (reverses_*) supaya tidak dikira jurnal kirimannya sendiri.
		var source, ref, revSource, revRef *string
		var reverses *uuid.UUID
		err := tx.QueryRow(ctx, `SELECT e.source, e.ref, j.reverses_id, o.source, o.ref FROM journals j
			LEFT JOIN external_journals e ON e.journal_id = j.id LEFT JOIN external_journals o ON o.journal_id = j.reverses_id
			WHERE j.id = $1`, d["id"]).Scan(&source, &ref, &reverses, &revSource, &revRef)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if source != nil {
			d["source"], d["ref"] = source, ref
		}
		if reverses != nil {
			d["reverses"] = reverses
		}
		if revSource != nil {
			d["reverses_source"], d["reverses_ref"] = revSource, revRef
		}
	}
	payload, err := json.Marshal(map[string]any{"event": ev, "company_id": companyID, "entity": entity, "entity_id": entityID,
		"detail": d, "at": time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO webhook_deliveries (company_id, endpoint_id, event, payload)
		SELECT $1, e.id, $2, $3 FROM webhook_endpoints e WHERE e.company_id = $1 AND e.active AND $2 = ANY(e.events)`, companyID, ev, payload)
	return err
}
