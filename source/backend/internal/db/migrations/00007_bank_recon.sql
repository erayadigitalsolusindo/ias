-- +goose Up
-- Rekonsiliasi bank manual: saldo rekening koran per tanggal, baris jurnal yang dicocokkan.

CREATE TABLE bank_statements (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id      uuid NOT NULL REFERENCES gl_accounts(id),
  as_of           date NOT NULL,
  closing_balance numeric(18,2) NOT NULL CHECK (closing_balance >= 0),
  note            text NOT NULL DEFAULT '',
  created_by      uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, account_id, as_of)
);

CREATE TABLE bank_recon_marks (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  statement_id uuid NOT NULL REFERENCES bank_statements(id) ON DELETE CASCADE,
  journal_id   uuid NOT NULL REFERENCES journals(id) ON DELETE CASCADE,
  account_id   uuid NOT NULL REFERENCES gl_accounts(id),
  marked_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  marked_at    timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (statement_id, journal_id, account_id)
);
CREATE INDEX ON bank_statements (company_id, account_id, as_of DESC);

ALTER TABLE bank_statements ENABLE ROW LEVEL SECURITY;
ALTER TABLE bank_recon_marks ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON bank_statements USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON bank_recon_marks USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE bank_recon_marks, bank_statements;
