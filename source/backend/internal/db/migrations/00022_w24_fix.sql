-- +goose Up
-- Perbaikan: faktur pengganti yang dibatalkan tidak boleh menghalangi penggantian baru.
DROP INDEX IF EXISTS tax_out_invoices_replaces_id_idx;
CREATE UNIQUE INDEX ON tax_out_invoices (replaces_id) WHERE replaces_id IS NOT NULL AND status <> 'canceled';

-- +goose Down
DROP INDEX IF EXISTS tax_out_invoices_replaces_id_idx;
CREATE UNIQUE INDEX ON tax_out_invoices (replaces_id) WHERE replaces_id IS NOT NULL;
