-- +goose Up
-- W19: multi-mata uang + kurs. Buku besar tetap IDR; dokumen menyimpan mata uang, kurs, dan nilai valas.
-- Kurs & kurs pajak adalah data bersama (bukan per perusahaan): hanya satu proses yang memanggil provider.

CREATE TABLE currencies (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code ~ '^[A-Z]{3}$'),
  name       text NOT NULL,
  symbol     text NOT NULL DEFAULT '',
  decimals   int NOT NULL DEFAULT 2 CHECK (decimals BETWEEN 0 AND 4),
  active     boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, code)
);
ALTER TABLE currencies ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON currencies USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Riwayat kurs: tidak dihapus, hanya versi baru. Kurs manual/impor menang atas provider pada tanggal yang sama.
CREATE TABLE fx_rates (
  id          bigserial PRIMARY KEY,
  code        text NOT NULL CHECK (code ~ '^[A-Z]{3}$'),
  rate_date   date NOT NULL,
  rate        numeric(24,10) NOT NULL CHECK (rate > 0),   -- IDR per 1 unit mata uang asing
  source      text NOT NULL CHECK (source IN ('provider','manual','import')),
  note        text NOT NULL DEFAULT '',
  snapshot_at timestamptz NOT NULL DEFAULT now(),
  created_by  uuid REFERENCES accounts(id) ON DELETE SET NULL
);
CREATE INDEX fx_rates_lookup ON fx_rates (code, rate_date, source, snapshot_at DESC);
CREATE INDEX fx_rates_latest ON fx_rates (snapshot_at DESC);

-- Kurs pajak KMK mingguan (berlaku Senin–Minggu), terpisah dari kurs akuntansi.
CREATE TABLE fx_tax_rates (
  code       text NOT NULL CHECK (code ~ '^[A-Z]{3}$'),
  week_start date NOT NULL,
  rate       numeric(24,10) NOT NULL CHECK (rate > 0),
  source     text NOT NULL DEFAULT '',
  fetched_at timestamptz NOT NULL DEFAULT now(),
  created_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  PRIMARY KEY (code, week_start)
);

CREATE TABLE fx_settings (
  company_id     uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  gain_account_id uuid REFERENCES gl_accounts(id),   -- laba selisih kurs (pendapatan lain)
  loss_account_id uuid REFERENCES gl_accounts(id),   -- rugi selisih kurs (beban lain)
  auto_fetch     boolean NOT NULL DEFAULT true,
  updated_at     timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE fx_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON fx_settings USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Log panggilan provider (panel operator: kuota, galat, tanggal kurs terakhir).
CREATE TABLE fx_fetch_log (
  id       bigserial PRIMARY KEY,
  at       timestamptz NOT NULL DEFAULT now(),
  slot     text NOT NULL DEFAULT '',
  ok       boolean NOT NULL,
  message  text NOT NULL DEFAULT '',
  requests int NOT NULL DEFAULT 0
);
CREATE INDEX ON fx_fetch_log (at DESC);

-- Dokumen: nilai tetap IDR (net/tax/total), ditambah mata uang, kurs tersalin, dan nilai valas.
ALTER TABLE sales_invoices
  ADD COLUMN currency text NOT NULL DEFAULT 'IDR' CHECK (currency ~ '^[A-Z]{3}$'),
  ADD COLUMN fx_rate numeric(24,10) NOT NULL DEFAULT 1 CHECK (fx_rate > 0),
  ADD COLUMN fx_note text NOT NULL DEFAULT '',
  ADD COLUMN total_foreign numeric(18,2);
UPDATE sales_invoices SET total_foreign = total;
ALTER TABLE sales_invoices ALTER COLUMN total_foreign SET NOT NULL,
  ADD CONSTRAINT sales_invoices_total_foreign CHECK (total_foreign > 0);

ALTER TABLE sales_receipts
  ADD COLUMN currency text NOT NULL DEFAULT 'IDR' CHECK (currency ~ '^[A-Z]{3}$'),
  ADD COLUMN fx_rate numeric(24,10) NOT NULL DEFAULT 1 CHECK (fx_rate > 0),
  ADD COLUMN fx_note text NOT NULL DEFAULT '',
  ADD COLUMN amount_foreign numeric(18,2);
UPDATE sales_receipts SET amount_foreign = amount;
ALTER TABLE sales_receipts ALTER COLUMN amount_foreign SET NOT NULL,
  ADD CONSTRAINT sales_receipts_amount_foreign CHECK (amount_foreign > 0);

ALTER TABLE sales_allocations
  ADD COLUMN amount_foreign numeric(18,2),
  ADD COLUMN fx_diff numeric(18,2) NOT NULL DEFAULT 0;
UPDATE sales_allocations SET amount_foreign = amount;
ALTER TABLE sales_allocations ALTER COLUMN amount_foreign SET NOT NULL;

ALTER TABLE purchase_bills
  ADD COLUMN currency text NOT NULL DEFAULT 'IDR' CHECK (currency ~ '^[A-Z]{3}$'),
  ADD COLUMN fx_rate numeric(24,10) NOT NULL DEFAULT 1 CHECK (fx_rate > 0),
  ADD COLUMN fx_note text NOT NULL DEFAULT '',
  ADD COLUMN total_foreign numeric(18,2);
UPDATE purchase_bills SET total_foreign = total;
ALTER TABLE purchase_bills ALTER COLUMN total_foreign SET NOT NULL,
  ADD CONSTRAINT purchase_bills_total_foreign CHECK (total_foreign > 0);

ALTER TABLE purchase_payments
  ADD COLUMN currency text NOT NULL DEFAULT 'IDR' CHECK (currency ~ '^[A-Z]{3}$'),
  ADD COLUMN fx_rate numeric(24,10) NOT NULL DEFAULT 1 CHECK (fx_rate > 0),
  ADD COLUMN fx_note text NOT NULL DEFAULT '',
  ADD COLUMN amount_foreign numeric(18,2);
UPDATE purchase_payments SET amount_foreign = amount;
ALTER TABLE purchase_payments ALTER COLUMN amount_foreign SET NOT NULL,
  ADD CONSTRAINT purchase_payments_amount_foreign CHECK (amount_foreign > 0);

ALTER TABLE purchase_allocations
  ADD COLUMN amount_foreign numeric(18,2),
  ADD COLUMN fx_diff numeric(18,2) NOT NULL DEFAULT 0;
UPDATE purchase_allocations SET amount_foreign = amount;
ALTER TABLE purchase_allocations ALTER COLUMN amount_foreign SET NOT NULL;

-- +goose Down
ALTER TABLE purchase_allocations DROP COLUMN fx_diff, DROP COLUMN amount_foreign;
ALTER TABLE purchase_payments DROP CONSTRAINT purchase_payments_amount_foreign, DROP COLUMN amount_foreign, DROP COLUMN fx_note, DROP COLUMN fx_rate, DROP COLUMN currency;
ALTER TABLE purchase_bills DROP CONSTRAINT purchase_bills_total_foreign, DROP COLUMN total_foreign, DROP COLUMN fx_note, DROP COLUMN fx_rate, DROP COLUMN currency;
ALTER TABLE sales_allocations DROP COLUMN fx_diff, DROP COLUMN amount_foreign;
ALTER TABLE sales_receipts DROP CONSTRAINT sales_receipts_amount_foreign, DROP COLUMN amount_foreign, DROP COLUMN fx_note, DROP COLUMN fx_rate, DROP COLUMN currency;
ALTER TABLE sales_invoices DROP CONSTRAINT sales_invoices_total_foreign, DROP COLUMN total_foreign, DROP COLUMN fx_note, DROP COLUMN fx_rate, DROP COLUMN currency;
DROP TABLE fx_fetch_log, fx_settings, fx_tax_rates, fx_rates, currencies;
