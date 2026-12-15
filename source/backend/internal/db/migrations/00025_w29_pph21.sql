-- +goose Up
-- W29: PPh 21 — master karyawan pajak, tabel TER dari lampiran resmi, dan perhitungan bulanan.
CREATE TABLE payroll_employees (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code        text NOT NULL CHECK (code <> ''),
  name        text NOT NULL CHECK (name <> ''),
  npwp        text CHECK (npwp ~ '^[0-9]{16}$'),
  nik         text CHECK (nik ~ '^[0-9]{16}$'),
  ptkp_status text NOT NULL CHECK (ptkp_status IN ('TK/0','TK/1','TK/2','TK/3','K/0','K/1','K/2','K/3')),
  dtp         boolean NOT NULL DEFAULT false, -- ditanggung pemerintah
  active      boolean NOT NULL DEFAULT true,
  created_by  uuid REFERENCES accounts(id),
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, code)
);
CREATE INDEX ON payroll_employees (company_id, active);

-- Tarif efektif rata-rata (TER) per kategori A/B/C. Angka resmi diunggah operator,
-- bukan ditanam di kode: tarif bawaan belum terverifikasi.
CREATE TABLE payroll_ter_brackets (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  category   text NOT NULL CHECK (category IN ('A','B','C')),
  min_gross  numeric(18,2) NOT NULL CHECK (min_gross >= 0),
  max_gross  numeric(18,2) CHECK (max_gross IS NULL OR max_gross > min_gross),
  rate       numeric(6,3) NOT NULL CHECK (rate >= 0 AND rate <= 100),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, category, min_gross)
);

CREATE TABLE payroll_runs (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  period     text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  method     text NOT NULL DEFAULT 'ter',
  created_by uuid REFERENCES accounts(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, period)
);

CREATE TABLE payroll_run_lines (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  run_id      uuid NOT NULL REFERENCES payroll_runs(id) ON DELETE CASCADE,
  employee_id uuid NOT NULL REFERENCES payroll_employees(id),
  gross       numeric(18,2) NOT NULL CHECK (gross > 0),
  rate        numeric(6,3) NOT NULL,
  pph21       numeric(18,2) NOT NULL CHECK (pph21 >= 0),
  dtp_amount  numeric(18,2) NOT NULL DEFAULT 0 CHECK (dtp_amount >= 0),
  UNIQUE (run_id, employee_id)
);
CREATE INDEX ON payroll_run_lines (company_id, employee_id);

ALTER TABLE payroll_employees ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll_ter_brackets ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll_runs ENABLE ROW LEVEL SECURITY;
ALTER TABLE payroll_run_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON payroll_employees USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON payroll_ter_brackets USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON payroll_runs USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON payroll_run_lines USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE payroll_run_lines;
DROP TABLE payroll_runs;
DROP TABLE payroll_ter_brackets;
DROP TABLE payroll_employees;
