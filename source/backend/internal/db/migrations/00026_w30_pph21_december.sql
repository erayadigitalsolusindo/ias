-- +goose Up
-- W30: perhitungan PPh 21 Desember (setahun) dan verifikasi tabel TER.
ALTER TABLE payroll_run_lines
  ADD COLUMN annual_gross  numeric(18,2),
  ADD COLUMN biaya_jabatan numeric(18,2),
  ADD COLUMN ptkp_amount   numeric(18,2),
  ADD COLUMN pkp           numeric(18,2),
  ADD COLUMN annual_tax    numeric(18,2),
  ADD COLUMN withheld      numeric(18,2);

CREATE TABLE payroll_ter_verifications (
  company_id  uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  rows        int NOT NULL,
  source      text NOT NULL,
  verified_by uuid REFERENCES accounts(id),
  verified_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE payroll_ter_verifications ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_ter_verifications USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_ter_verifications;
ALTER TABLE payroll_run_lines
  DROP COLUMN annual_gross, DROP COLUMN biaya_jabatan, DROP COLUMN ptkp_amount,
  DROP COLUMN pkp, DROP COLUMN annual_tax, DROP COLUMN withheld;
