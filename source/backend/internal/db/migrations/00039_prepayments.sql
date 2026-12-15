-- +goose Up
-- Sewa dibayar di muka: jadwal amortisasi garis lurus bulanan, dijurnal per masa (draf) lewat run.
CREATE TABLE prepayments (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name               text NOT NULL CHECK (name <> ''),
  memo               text NOT NULL DEFAULT '',
  start_on           date NOT NULL,                       -- bulan pertama amortisasi
  months             int  NOT NULL CHECK (months BETWEEN 1 AND 600),
  amount             numeric(18,2) NOT NULL CHECK (amount > 0),
  prepaid_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  expense_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  created_by         uuid REFERENCES accounts(id),
  created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON prepayments (company_id);
ALTER TABLE prepayments ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON prepayments USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE prepayment_amort (
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  prepayment_id uuid NOT NULL REFERENCES prepayments(id) ON DELETE CASCADE,
  period        text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  amount        numeric(18,2) NOT NULL CHECK (amount >= 0),
  journal_id    uuid REFERENCES journals(id) ON DELETE SET NULL, -- jurnal draf dihapus -> baris bisa dijalankan lagi
  PRIMARY KEY (prepayment_id, period)
);
CREATE INDEX ON prepayment_amort (company_id, period);
ALTER TABLE prepayment_amort ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON prepayment_amort USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE prepayment_amort, prepayments;
