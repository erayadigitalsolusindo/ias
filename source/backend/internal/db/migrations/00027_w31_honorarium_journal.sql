-- +goose Up
-- W31: setelan akun gaji, honorarium PPh 21, dan jurnal gaji otomatis.
ALTER TABLE payroll_runs ADD COLUMN journal_id uuid REFERENCES journals(id);

CREATE TABLE payroll_settings (
  company_id       uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  salary_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  pph21_account_id  uuid NOT NULL REFERENCES gl_accounts(id),
  cash_account_id   uuid NOT NULL REFERENCES gl_accounts(id),
  updated_at        timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE payroll_settings ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_settings USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE payroll_honoraria (
  id          uuid PRIMARY KEY,
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  hdate       date NOT NULL,
  kind        text NOT NULL CHECK (kind IN ('bukan_pegawai', 'harian')),
  recipient   text NOT NULL,
  npwp        text NOT NULL DEFAULT '',
  gross       numeric(18,2) NOT NULL,
  dpp         numeric(18,2) NOT NULL,
  pph21       numeric(18,2) NOT NULL,
  note        text NOT NULL DEFAULT '',
  journal_id  uuid REFERENCES journals(id),
  created_by  uuid REFERENCES accounts(id),
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payroll_honoraria_company_date ON payroll_honoraria (company_id, hdate DESC);
ALTER TABLE payroll_honoraria ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_honoraria USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_honoraria;
DROP TABLE payroll_settings;
ALTER TABLE payroll_runs DROP COLUMN journal_id;
