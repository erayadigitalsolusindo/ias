-- +goose Up
-- W34: aset tetap — setelan akun, daftar aset, penyusutan komersial bulanan (jurnal draf).

CREATE TABLE asset_settings (
  company_id              uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  asset_account_id        uuid NOT NULL REFERENCES gl_accounts(id),
  accum_account_id        uuid NOT NULL REFERENCES gl_accounts(id),
  depr_expense_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  gain_loss_account_id    uuid NOT NULL REFERENCES gl_accounts(id),
  updated_at              timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE asset_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_settings USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE fixed_assets (
  id                   uuid PRIMARY KEY,
  company_id           uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number               text NOT NULL,
  name                 text NOT NULL CHECK (name <> ''),
  category             text NOT NULL DEFAULT '',
  memo                 text NOT NULL DEFAULT '',
  acquired_on          date NOT NULL,
  in_service_on        date NOT NULL,
  cost                 numeric(18,2) NOT NULL CHECK (cost > 0),
  salvage              numeric(18,2) NOT NULL DEFAULT 0 CHECK (salvage >= 0),
  life_months          int NOT NULL CHECK (life_months BETWEEN 1 AND 600),
  method               text NOT NULL CHECK (method IN ('straight_line', 'declining_balance')),
  rate_bp              int NOT NULL DEFAULT 0 CHECK (rate_bp BETWEEN 0 AND 10000), -- tarif tahunan, 1 = 0,01%
  bill_id              uuid REFERENCES purchase_bills(id),
  acq_journal_id       uuid REFERENCES journals(id),
  status               text NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'disposed')),
  disposed_on          date,
  disposal_proceeds    numeric(18,2),
  disposal_number      text,
  disposal_account_id  uuid REFERENCES gl_accounts(id),
  disposal_journal_id  uuid REFERENCES journals(id),
  created_by           uuid REFERENCES accounts(id),
  created_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK (salvage < cost),
  CHECK (in_service_on >= acquired_on),
  CHECK ((method = 'declining_balance') = (rate_bp > 0)),
  CHECK ((status = 'disposed') = (disposed_on IS NOT NULL AND disposal_proceeds IS NOT NULL AND disposal_journal_id IS NOT NULL))
);
CREATE INDEX ON fixed_assets (company_id, status);
CREATE INDEX ON fixed_assets (bill_id) WHERE bill_id IS NOT NULL;
ALTER TABLE fixed_assets ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON fixed_assets USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Satu run per masa; jurnal draf (NULL bila total masa itu 0).
CREATE TABLE asset_depr_runs (
  id         uuid PRIMARY KEY,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  period     text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  journal_id uuid REFERENCES journals(id),
  created_by uuid REFERENCES accounts(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, period)
);
ALTER TABLE asset_depr_runs ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_depr_runs USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE asset_depreciation (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  asset_id    uuid NOT NULL REFERENCES fixed_assets(id),
  run_id      uuid NOT NULL REFERENCES asset_depr_runs(id),
  period      text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  amount      numeric(18,2) NOT NULL CHECK (amount >= 0),
  accum_after numeric(18,2) NOT NULL CHECK (accum_after >= 0),
  UNIQUE (asset_id, period)
);
CREATE INDEX ON asset_depreciation (run_id);
CREATE INDEX ON asset_depreciation (company_id, period);
ALTER TABLE asset_depreciation ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_depreciation USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE asset_depreciation;
DROP TABLE asset_depr_runs;
DROP TABLE fixed_assets;
DROP TABLE asset_settings;
