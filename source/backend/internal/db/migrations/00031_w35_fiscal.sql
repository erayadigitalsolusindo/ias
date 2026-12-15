-- +goose Up
-- W35: penyusutan fiskal. Tarif TIDAK ditanam: perusahaan mengimpor kelompok aset dari lampiran resmi (PMK 72/2023) beserta sumbernya.
-- Buku fiskal hanya hitungan laporan; buku besar tetap komersial.

CREATE TABLE asset_fiscal_groups (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code <> ''),
  name       text NOT NULL DEFAULT '',
  life_years int  NOT NULL CHECK (life_years BETWEEN 1 AND 100),
  db_rate_bp int  CHECK (db_rate_bp BETWEEN 1 AND 10000), -- NULL = hanya garis lurus (mis. bangunan)
  PRIMARY KEY (company_id, code)
);
ALTER TABLE asset_fiscal_groups ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_fiscal_groups USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

CREATE TABLE asset_fiscal_source (
  company_id uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  source     text NOT NULL CHECK (source <> ''),
  updated_at timestamptz NOT NULL DEFAULT now()
);
ALTER TABLE asset_fiscal_source ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON asset_fiscal_source USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

ALTER TABLE fixed_assets
  ADD COLUMN fiscal_group  text,
  ADD COLUMN fiscal_method text CHECK (fiscal_method IN ('straight_line', 'declining_balance')),
  ADD CHECK ((fiscal_group IS NULL) = (fiscal_method IS NULL));

-- +goose Down
ALTER TABLE fixed_assets DROP COLUMN fiscal_group, DROP COLUMN fiscal_method;
DROP TABLE asset_fiscal_source;
DROP TABLE asset_fiscal_groups;
