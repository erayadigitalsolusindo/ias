-- +goose Up
-- W15–16: pembelian & hutang. Semua bertenant (company_id + RLS). Jurnal lewat jalur posting yang sama (cermin 00011).

CREATE TABLE purchase_settings (
  company_id         uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  ap_account_id      uuid NOT NULL REFERENCES gl_accounts(id),   -- utang usaha
  expense_account_id uuid NOT NULL REFERENCES gl_accounts(id),   -- beban/pembelian bawaan
  tax_account_id     uuid REFERENCES gl_accounts(id),            -- PPN masukan
  advance_account_id uuid REFERENCES gl_accounts(id),            -- uang muka pemasok
  cash_account_id    uuid REFERENCES gl_accounts(id),            -- kas/bank bawaan untuk pembayaran
  term_days          int NOT NULL DEFAULT 30 CHECK (term_days BETWEEN 0 AND 365),
  updated_at         timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE purchase_orders (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number        text NOT NULL,
  supplier_id   uuid NOT NULL REFERENCES partners(id),
  order_date    date NOT NULL,
  expected_date date,
  status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','sent','partial','completed','cancelled')),
  with_tax      boolean NOT NULL DEFAULT false,
  memo          text NOT NULL DEFAULT '',
  created_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);

-- Tagihan (bill) dan nota debit (retur). Salinan pajak (termasuk kreditabel) disimpan di dokumen (NFR-TX-01).
CREATE TABLE purchase_bills (
  id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind             text NOT NULL CHECK (kind IN ('bill','debit_note')),
  number           text NOT NULL,
  supplier_ref     text NOT NULL DEFAULT '',                       -- nomor faktur dari pemasok
  supplier_id      uuid NOT NULL REFERENCES partners(id),
  doc_date         date NOT NULL,
  due_date         date NOT NULL,
  ref_bill_id      uuid REFERENCES purchase_bills(id),
  order_id         uuid REFERENCES purchase_orders(id),
  memo             text NOT NULL DEFAULT '',
  net              numeric(18,2) NOT NULL CHECK (net > 0),
  tax              numeric(18,2) NOT NULL DEFAULT 0 CHECK (tax >= 0),
  total            numeric(18,2) NOT NULL CHECK (total > 0),
  tax_creditable   boolean NOT NULL DEFAULT false,                 -- true: Dr PPN masukan; false: PPN menjadi bagian beban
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
  CHECK ((kind = 'debit_note') = (ref_bill_id IS NOT NULL)),
  CHECK ((tax_code IS NULL) = (tax = 0))
);
CREATE INDEX ON purchase_bills (company_id, supplier_id, doc_date);
CREATE INDEX ON purchase_bills (ref_bill_id);
CREATE UNIQUE INDEX ON purchase_bills (order_id) WHERE order_id IS NOT NULL;

CREATE TABLE purchase_lines (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  order_id     uuid REFERENCES purchase_orders(id) ON DELETE CASCADE,
  bill_id      uuid REFERENCES purchase_bills(id) ON DELETE CASCADE,
  line_no      int NOT NULL,
  item_id      uuid REFERENCES items(id),
  description  text NOT NULL,
  qty          numeric(18,4) NOT NULL CHECK (qty > 0),
  price        numeric(18,2) NOT NULL CHECK (price >= 0),
  discount_pct numeric(5,2) NOT NULL DEFAULT 0 CHECK (discount_pct BETWEEN 0 AND 100),
  net          numeric(18,2) NOT NULL,
  CHECK ((order_id IS NULL) <> (bill_id IS NULL))
);
CREATE INDEX ON purchase_lines (order_id);
CREATE INDEX ON purchase_lines (bill_id);

CREATE TABLE purchase_payments (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind               text NOT NULL CHECK (kind IN ('payment','no_bill')),
  number             text NOT NULL,
  supplier_id        uuid REFERENCES partners(id),
  pay_date           date NOT NULL,
  cash_account_id    uuid NOT NULL REFERENCES gl_accounts(id),
  counter_account_id uuid REFERENCES gl_accounts(id),
  amount             numeric(18,2) NOT NULL CHECK (amount > 0),
  memo               text NOT NULL DEFAULT '',
  journal_id         uuid NOT NULL REFERENCES journals(id),
  created_by         uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK ((kind = 'payment') = (supplier_id IS NOT NULL AND counter_account_id IS NULL))
);

-- Alokasi pembayaran ke tagihan; alloc_date = tanggal alokasi (uang muka dialokasikan belakangan).
CREATE TABLE purchase_allocations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  payment_id  uuid NOT NULL REFERENCES purchase_payments(id) ON DELETE CASCADE,
  bill_id     uuid NOT NULL REFERENCES purchase_bills(id),
  amount      numeric(18,2) NOT NULL CHECK (amount > 0),
  alloc_date  date NOT NULL
);
CREATE INDEX ON purchase_allocations (bill_id);
CREATE INDEX ON purchase_allocations (payment_id);

-- Biaya langsung tanpa tagihan: Dr beban / Cr kas-bank.
CREATE TABLE purchase_expenses (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number             text NOT NULL,
  supplier_id        uuid REFERENCES partners(id),
  exp_date           date NOT NULL,
  expense_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  cash_account_id    uuid NOT NULL REFERENCES gl_accounts(id),
  amount             numeric(18,2) NOT NULL CHECK (amount > 0),
  memo               text NOT NULL DEFAULT '',
  journal_id         uuid NOT NULL REFERENCES journals(id),
  created_by         uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);

ALTER TABLE purchase_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_settings USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_orders ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_orders USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_bills ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_bills USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_lines USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_payments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_payments USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_allocations ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_allocations USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE purchase_expenses ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON purchase_expenses USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE purchase_expenses, purchase_allocations, purchase_payments, purchase_lines, purchase_bills, purchase_orders, purchase_settings;
