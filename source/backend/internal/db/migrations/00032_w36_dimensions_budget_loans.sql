-- +goose Up
-- W36: pusat biaya/laba (label pada baris jurnal), anggaran, laporan kustom tersimpan, pinjaman pembiayaan (FR-EQ-03).

CREATE TABLE cost_centers (
  id         uuid PRIMARY KEY,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code <> ''),
  name       text NOT NULL CHECK (name <> ''),
  kind       text NOT NULL CHECK (kind IN ('cost', 'profit')),
  active     boolean NOT NULL DEFAULT true,
  UNIQUE (company_id, code)
);
ALTER TABLE cost_centers ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON cost_centers USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Hanya label; jurnal tetap menentukan akun. Baris terposting tetap tak bisa diubah (kebijakan jurnal yang ada).
ALTER TABLE journal_lines ADD COLUMN cost_center_id uuid REFERENCES cost_centers(id);
CREATE INDEX ON journal_lines (company_id, cost_center_id) WHERE cost_center_id IS NOT NULL;

CREATE TABLE budget_lines (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  year       int  NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  account_id uuid NOT NULL REFERENCES gl_accounts(id),
  month      int  NOT NULL CHECK (month BETWEEN 1 AND 12),
  amount     numeric(18,2) NOT NULL,
  PRIMARY KEY (company_id, year, account_id, month)
);
ALTER TABLE budget_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON budget_lines USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE saved_reports (
  id         uuid PRIMARY KEY,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL CHECK (name <> ''),
  config     jsonb NOT NULL,
  created_by uuid REFERENCES accounts(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, name)
);
ALTER TABLE saved_reports ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON saved_reports USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE financing_loans (
  id                   uuid PRIMARY KEY,
  company_id           uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number               text NOT NULL,
  kind                 text NOT NULL CHECK (kind IN ('shareholder', 'bank', 'other')),
  lender               text NOT NULL CHECK (lender <> ''),
  shareholder_id       uuid REFERENCES shareholders(id),
  principal            numeric(18,2) NOT NULL CHECK (principal > 0),
  rate_bp              int NOT NULL CHECK (rate_bp BETWEEN 0 AND 10000), -- bunga tahunan, 1 = 0,01%
  term_months          int NOT NULL CHECK (term_months BETWEEN 1 AND 600),
  start_date           date NOT NULL,
  schedule             text NOT NULL CHECK (schedule IN ('annuity', 'flat')),
  liability_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  interest_account_id  uuid NOT NULL REFERENCES gl_accounts(id),
  disburse_journal_id  uuid NOT NULL REFERENCES journals(id),
  created_by           uuid REFERENCES accounts(id),
  created_at           timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);
ALTER TABLE financing_loans ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON financing_loans USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE financing_payments (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  loan_id    uuid NOT NULL REFERENCES financing_loans(id),
  seq        int  NOT NULL CHECK (seq >= 1),
  paid_on    date NOT NULL,
  principal  numeric(18,2) NOT NULL CHECK (principal >= 0),
  interest   numeric(18,2) NOT NULL CHECK (interest >= 0),
  journal_id uuid NOT NULL REFERENCES journals(id),
  UNIQUE (loan_id, seq)
);
ALTER TABLE financing_payments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON financing_payments USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE financing_payments;
DROP TABLE financing_loans;
DROP TABLE saved_reports;
DROP TABLE budget_lines;
ALTER TABLE journal_lines DROP COLUMN cost_center_id;
DROP TABLE cost_centers;
