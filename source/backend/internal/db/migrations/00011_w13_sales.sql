-- +goose Up
-- W13–14: penjualan & piutang. Semua bertenant (company_id + RLS). Jurnal dibuat lewat jalur posting yang sama.

CREATE TABLE sales_settings (
  company_id         uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  ar_account_id      uuid NOT NULL REFERENCES gl_accounts(id),
  revenue_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  tax_account_id     uuid REFERENCES gl_accounts(id),   -- PPN keluaran
  advance_account_id uuid REFERENCES gl_accounts(id),   -- uang muka pelanggan
  term_days          int NOT NULL DEFAULT 30 CHECK (term_days BETWEEN 0 AND 365),
  updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE sales_quotes (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number      text NOT NULL,
  customer_id uuid NOT NULL REFERENCES partners(id),
  quote_date  date NOT NULL,
  valid_until date,
  status      text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','sent','accepted','rejected','invoiced')),
  with_tax    boolean NOT NULL DEFAULT false,
  memo        text NOT NULL DEFAULT '',
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);

-- Faktur dan nota kredit. Salinan tarif/kode/versi aturan pajak disimpan di faktur (NFR-TX-01).
CREATE TABLE sales_invoices (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind             text NOT NULL CHECK (kind IN ('invoice','credit_note')),
  number           text NOT NULL,
  customer_id      uuid NOT NULL REFERENCES partners(id),
  doc_date         date NOT NULL,
  due_date         date NOT NULL,
  ref_invoice_id   uuid REFERENCES sales_invoices(id),
  quote_id         uuid REFERENCES sales_quotes(id),
  memo             text NOT NULL DEFAULT '',
  net              numeric(18,2) NOT NULL CHECK (net > 0),
  tax              numeric(18,2) NOT NULL DEFAULT 0 CHECK (tax >= 0),
  total            numeric(18,2) NOT NULL CHECK (total > 0),
  tax_code         text,
  tax_rate         numeric(7,4),
  tax_base_num     int,
  tax_base_den     int,
  tax_rule_id      uuid REFERENCES tax_rules(id),
  tax_valid_from   date,
  tax_verification text,
  journal_id       uuid NOT NULL REFERENCES journals(id),
  created_by       uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK ((kind = 'credit_note') = (ref_invoice_id IS NOT NULL)),
  CHECK ((tax_code IS NULL) = (tax = 0))
);
CREATE INDEX ON sales_invoices (company_id, customer_id, doc_date);
CREATE INDEX ON sales_invoices (ref_invoice_id);
CREATE UNIQUE INDEX ON sales_invoices (quote_id) WHERE quote_id IS NOT NULL;

CREATE TABLE sales_lines (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  quote_id     uuid REFERENCES sales_quotes(id) ON DELETE CASCADE,
  invoice_id   uuid REFERENCES sales_invoices(id) ON DELETE CASCADE,
  line_no      int NOT NULL,
  item_id      uuid REFERENCES items(id),
  description  text NOT NULL,
  qty          numeric(18,4) NOT NULL CHECK (qty > 0),
  price        numeric(18,2) NOT NULL CHECK (price >= 0),
  discount_pct numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_pct BETWEEN 0 AND 100),
  net          numeric(18,2) NOT NULL,
  CHECK ((quote_id IS NULL) <> (invoice_id IS NULL))
);
CREATE INDEX ON sales_lines (quote_id);
CREATE INDEX ON sales_lines (invoice_id);

CREATE TABLE sales_receipts (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind               text NOT NULL CHECK (kind IN ('payment','no_invoice')),
  number             text NOT NULL,
  customer_id        uuid REFERENCES partners(id),
  receipt_date       date NOT NULL,
  cash_account_id    uuid NOT NULL REFERENCES gl_accounts(id),
  counter_account_id uuid REFERENCES gl_accounts(id),
  amount             numeric(18,2) NOT NULL CHECK (amount > 0),
  memo               text NOT NULL DEFAULT '',
  journal_id         uuid NOT NULL REFERENCES journals(id),
  created_by         uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK ((kind = 'payment') = (customer_id IS NOT NULL AND counter_account_id IS NULL))
);

-- Alokasi penerimaan ke faktur; alloc_date = tanggal alokasi (uang muka dialokasikan belakangan).
CREATE TABLE sales_allocations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  receipt_id  uuid NOT NULL REFERENCES sales_receipts(id) ON DELETE CASCADE,
  invoice_id  uuid NOT NULL REFERENCES sales_invoices(id),
  amount      numeric(18,2) NOT NULL CHECK (amount > 0),
  alloc_date  date NOT NULL
);
CREATE INDEX ON sales_allocations (invoice_id);
CREATE INDEX ON sales_allocations (receipt_id);

ALTER TABLE sales_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_quotes ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_invoices ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_lines ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_receipts ENABLE ROW LEVEL SECURITY;
ALTER TABLE sales_allocations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON sales_settings USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON sales_quotes USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON sales_invoices USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON sales_lines USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON sales_receipts USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON sales_allocations USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE sales_allocations, sales_receipts, sales_lines, sales_invoices, sales_quotes, sales_settings;
