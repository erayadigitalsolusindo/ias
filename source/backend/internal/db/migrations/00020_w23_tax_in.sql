-- +goose Up
-- W23: faktur pajak masukan (NSFP penjual, masa dikreditkan, B3), faktur pengganti/batal,
-- dan nota retur dari nota kredit penjualan.

ALTER TABLE tax_out_invoices
  ADD COLUMN status_code    text NOT NULL DEFAULT '00' CHECK (status_code IN ('00','01')), -- 00 normal, 01 pengganti
  ADD COLUMN replaces_id    uuid REFERENCES tax_out_invoices(id),
  ADD COLUMN replaced_by_id uuid REFERENCES tax_out_invoices(id);
CREATE UNIQUE INDEX ON tax_out_invoices (replaces_id) WHERE replaces_id IS NOT NULL AND status <> 'canceled';
ALTER TABLE tax_out_invoices DROP CONSTRAINT tax_out_invoices_status_check;
ALTER TABLE tax_out_invoices ADD CONSTRAINT tax_out_invoices_status_check
  CHECK (status IN ('draft','issued','canceled','replaced'));
-- Satu dokumen aktif per faktur; dokumen yang sudah diganti tidak lagi dihitung aktif.
DROP INDEX IF EXISTS tax_out_invoices_company_id_sales_invoice_id_idx;
CREATE UNIQUE INDEX ON tax_out_invoices (company_id, sales_invoice_id) WHERE status IN ('draft','issued');

CREATE TABLE tax_in_invoices (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  purchase_bill_id uuid NOT NULL REFERENCES purchase_bills(id),
  nsfp            text NOT NULL CHECK (nsfp ~ '^[0-9]{17}$'),
  seller_name     text NOT NULL CHECK (seller_name <> ''),
  seller_npwp     text NOT NULL CHECK (seller_npwp ~ '^[0-9]{16}$'),
  doc_date        date NOT NULL,
  period          text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'), -- masa pajak dikreditkan
  dpp             numeric(18,2) NOT NULL CHECK (dpp > 0),
  ppn             numeric(18,2) NOT NULL CHECK (ppn > 0),
  creditable      boolean NOT NULL DEFAULT true,
  b3_reason       text CHECK (b3_reason IN ('incomplete','no_relation','exempt','other')),
  note            text,
  created_by      uuid REFERENCES accounts(id),
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, purchase_bill_id),
  UNIQUE (company_id, nsfp),
  CHECK (creditable OR b3_reason IS NOT NULL)
);
CREATE INDEX ON tax_in_invoices (company_id, period);

CREATE TABLE tax_return_notes (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  sales_invoice_id   uuid NOT NULL REFERENCES sales_invoices(id),  -- nota kredit sumber
  tax_out_invoice_id uuid REFERENCES tax_out_invoices(id),          -- faktur pajak asal (bila ada)
  number             text NOT NULL,
  doc_date           date NOT NULL,
  dpp                numeric(18,2) NOT NULL CHECK (dpp >= 0),
  ppn                numeric(18,2) NOT NULL CHECK (ppn > 0),
  created_by         uuid REFERENCES accounts(id),
  created_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, sales_invoice_id),
  UNIQUE (company_id, number)
);

ALTER TABLE tax_in_invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE tax_return_notes ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tax_in_invoices USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON tax_return_notes USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE tax_return_notes, tax_in_invoices;
ALTER TABLE tax_out_invoices
  DROP COLUMN status_code, DROP COLUMN replaces_id, DROP COLUMN replaced_by_id;
