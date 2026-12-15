-- +goose Up
-- W33: bukti potong PPh 21 tahunan 1721-A1. Salinan angka payroll saat terbit; tidak menyentuh jurnal.
CREATE TABLE payroll_a1_slips (
  id               uuid PRIMARY KEY,
  company_id       uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  employee_id      uuid NOT NULL REFERENCES payroll_employees(id),
  year             int  NOT NULL CHECK (year BETWEEN 2000 AND 2100),
  number           text NOT NULL,
  issue_date       date NOT NULL,
  employee_name    text NOT NULL,
  npwp             text,
  nik              text,
  ptkp_status      text NOT NULL,
  first_period     text NOT NULL,
  last_period      text NOT NULL,
  gross_total      numeric(18,2) NOT NULL,
  biaya_jabatan    numeric(18,2) NOT NULL,
  ptkp_amount      numeric(18,2) NOT NULL,
  pkp              numeric(18,2) NOT NULL,
  annual_tax       numeric(18,2) NOT NULL,
  withheld_jan_nov numeric(18,2) NOT NULL,
  pph21_december   numeric(18,2) NOT NULL,
  dtp_total        numeric(18,2) NOT NULL DEFAULT 0,
  signer_name      text NOT NULL,
  months           jsonb NOT NULL,
  created_by       uuid REFERENCES accounts(id),
  created_at       timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, employee_id, year),
  UNIQUE (company_id, number)
);
CREATE INDEX ON payroll_a1_slips (company_id, year);
ALTER TABLE payroll_a1_slips ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_a1_slips USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_a1_slips;
