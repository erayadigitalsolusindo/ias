-- +goose Up
-- W21–22: dokumen faktur pajak keluaran + nomor seri faktur pajak (NSFP) dari Coretax.
-- Dokumen hanya membaca faktur penjualan; jurnal tidak berubah.

CREATE TABLE tax_serials (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  year       int NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  number     text NOT NULL CHECK (number ~ '^[0-9]{17}$'),
  status     text NOT NULL DEFAULT 'available' CHECK (status IN ('available','used')),
  used_at    timestamptz,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, year, number)
);
CREATE INDEX ON tax_serials (company_id, year, status);

CREATE TABLE tax_out_invoices (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  sales_invoice_id uuid NOT NULL REFERENCES sales_invoices(id),
  status           text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','issued','canceled')),
  transaction_code text NOT NULL CHECK (transaction_code ~ '^(0[1-9]|10)$'),
  doc_date         date NOT NULL,
  buyer_name       text NOT NULL CHECK (buyer_name <> ''),
  buyer_npwp       text CHECK (buyer_npwp ~ '^[0-9]{16}$'),
  buyer_nik        text CHECK (buyer_nik ~ '^[0-9]{16}$'),
  buyer_nitku      text CHECK (buyer_nitku ~ '^[0-9]{22}$'),
  buyer_address    text,
  note             text,
  serial_id        uuid REFERENCES tax_serials(id),
  serial_number    text,
  dpp              numeric(18,2) NOT NULL CHECK (dpp >= 0),
  dpp_lain         numeric(18,2) NOT NULL CHECK (dpp_lain >= 0),
  ppn              numeric(18,2) NOT NULL CHECK (ppn > 0),
  tax_code         text NOT NULL,
  tax_rate         numeric(7,4) NOT NULL,
  tax_base_num     int NOT NULL,
  tax_base_den     int NOT NULL,
  tax_rule_id      uuid REFERENCES tax_rules(id),
  tax_valid_from   date NOT NULL,
  tax_verification text NOT NULL,
  issued_at        timestamptz,
  created_by       uuid REFERENCES accounts(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  CHECK ((buyer_npwp IS NOT NULL) <> (buyer_nik IS NOT NULL)),
  CHECK (status <> 'issued' OR serial_number IS NOT NULL)
);
-- Satu dokumen pajak aktif per faktur penjualan; pembeli wajib NPWP atau NIK (16 digit).
CREATE UNIQUE INDEX ON tax_out_invoices (company_id, sales_invoice_id) WHERE status <> 'canceled';
CREATE INDEX ON tax_out_invoices (company_id, doc_date);
CREATE INDEX ON tax_out_invoices (serial_id);

ALTER TABLE tax_serials ENABLE ROW LEVEL SECURITY;
ALTER TABLE tax_out_invoices ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tax_serials USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON tax_out_invoices USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE tax_out_invoices;
DROP TABLE tax_serials;
