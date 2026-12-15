-- +goose Up
-- W32: PPh 26 dan kunci jurnal payroll yang sudah diposting.
CREATE TABLE payroll_pph26 (
  id          uuid PRIMARY KEY,
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  pdate       date NOT NULL,
  recipient   text NOT NULL,
  country     text NOT NULL DEFAULT '',
  gross       numeric(18,2) NOT NULL,
  rate        numeric(5,2) NOT NULL,
  pph26       numeric(18,2) NOT NULL,
  note        text NOT NULL DEFAULT '',
  journal_id  uuid REFERENCES journals(id),
  created_by  uuid REFERENCES accounts(id),
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX payroll_pph26_company_date ON payroll_pph26 (company_id, pdate DESC);
ALTER TABLE payroll_pph26 ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_pph26 USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_pph26;
