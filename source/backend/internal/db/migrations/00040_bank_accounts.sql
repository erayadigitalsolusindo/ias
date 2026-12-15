-- +goose Up
-- Detail rekening bank per akun kas/bank + format laporan mutasi (pemetaan kolom) yang disimpan untuk impor.
CREATE TABLE bank_accounts (
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id       uuid NOT NULL REFERENCES gl_accounts(id) ON DELETE CASCADE,
  bank_name        text NOT NULL DEFAULT '',
  account_number   text NOT NULL DEFAULT '',
  account_name     text NOT NULL DEFAULT '',
  statement_format jsonb,
  PRIMARY KEY (account_id)
);
CREATE INDEX ON bank_accounts (company_id);
ALTER TABLE bank_accounts ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON bank_accounts USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE bank_accounts;
