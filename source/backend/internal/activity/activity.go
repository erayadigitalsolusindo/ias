// Package activity menulis log aktivitas append-only di transaksi pemanggil (NFR-07).
package activity

import (
	"context"
	"encoding/json"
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
var webhookEvents = map[string]string{
	"journal.create":       "journal.created",
	"journal.post":         "journal.posted",
	"sales_invoice.create": "invoice.created",
	"sales_receipt.create": "payment.received",
	"period.close":         "period.closed",
}

// emit menulis outbox pengiriman di transaksi yang sama; worker (paket integration) yang mengirim.
func emit(ctx context.Context, tx pgx.Tx, companyID uuid.UUID, action, entity, entityID string, detail []byte) error {
	ev, ok := webhookEvents[action]
	if !ok {
		return nil
	}
	payload, err := json.Marshal(map[string]any{"event": ev, "company_id": companyID, "entity": entity, "entity_id": entityID,
		"detail": json.RawMessage(detail), "at": time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO webhook_deliveries (company_id, endpoint_id, event, payload)
		SELECT $1, e.id, $2, $3 FROM webhook_endpoints e WHERE e.company_id = $1 AND e.active AND $2 = ANY(e.events)`, companyID, ev, payload)
	return err
}
