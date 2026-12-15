-- +goose Up
-- W26: hasil ekspor/impor Coretax per dokumen (faktur keluaran dan bukti potong).
CREATE TABLE tax_coretax_results (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind        text NOT NULL CHECK (kind IN ('faktur','bupot')),
  period      text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  doc_number  text NOT NULL,
  ref_id      uuid NOT NULL,
  status      text NOT NULL CHECK (status IN ('accepted','rejected')),
  message     text NOT NULL DEFAULT '',
  imported_by uuid REFERENCES accounts(id),
  imported_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, kind, doc_number)
);
ALTER TABLE tax_coretax_results ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tax_coretax_results USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE tax_coretax_results;
