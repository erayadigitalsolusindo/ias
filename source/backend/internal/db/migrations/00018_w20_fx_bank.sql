-- +goose Up
-- W20: kas/bank valas (FR-FX-07). Akun kas/bank punya mata uang; transaksi menyimpan nilai valas
-- di bank_fx_entries. Jurnal tetap rupiah memakai kurs transaksi.

ALTER TABLE gl_accounts ADD COLUMN currency text NOT NULL DEFAULT 'IDR'
  CHECK (currency ~ '^[A-Z]{3}$');

CREATE TABLE bank_fx_entries (
  id             bigserial PRIMARY KEY,
  company_id     uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  journal_id     uuid NOT NULL REFERENCES journals(id) ON DELETE CASCADE,
  account_id     uuid NOT NULL REFERENCES gl_accounts(id),
  entry_date     date NOT NULL,
  currency       text NOT NULL CHECK (currency ~ '^[A-Z]{3}$'),
  amount_foreign numeric(18,2) NOT NULL CHECK (amount_foreign > 0),
  fx_rate        numeric(24,10) NOT NULL CHECK (fx_rate > 0),
  kind           text NOT NULL CHECK (kind IN ('receipt','payment','transfer_in','transfer_out')),
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON bank_fx_entries (company_id, account_id, entry_date);

ALTER TABLE bank_fx_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON bank_fx_entries USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE bank_fx_entries;
ALTER TABLE gl_accounts DROP COLUMN currency;
