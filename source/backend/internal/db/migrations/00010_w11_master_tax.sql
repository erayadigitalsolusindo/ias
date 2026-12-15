-- +goose Up
-- W11–12: master barang/jasa (satuan, kategori), profil pajak perusahaan (NITKU), aturan & kode pajak bertanggal berlaku.

CREATE TABLE units (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code <> ''),
  name       text NOT NULL CHECK (name <> ''),
  UNIQUE (company_id, code)
);
CREATE TABLE item_categories (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL CHECK (name <> ''),
  UNIQUE (company_id, name)
);
CREATE TABLE items (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code        text NOT NULL CHECK (code <> ''),
  name        text NOT NULL CHECK (name <> ''),
  kind        text NOT NULL CHECK (kind IN ('goods','service')),
  unit_id     uuid REFERENCES units(id),
  category_id uuid REFERENCES item_categories(id),
  sale_price  numeric(18,2) NOT NULL DEFAULT 0 CHECK (sale_price >= 0),
  buy_price   numeric(18,2) NOT NULL DEFAULT 0 CHECK (buy_price >= 0),
  active      boolean NOT NULL DEFAULT true,
  created_at  timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, code)
);

-- Satu baris per perusahaan; hanya untuk perusahaan ber-NPWP (tax_enabled), dijaga service.
CREATE TABLE company_tax_profiles (
  company_id  uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  nitku       text CHECK (nitku ~ '^[0-9]{22}$'),
  tax_address text,
  pkp_since   date,
  updated_at  timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE units ENABLE ROW LEVEL SECURITY;
ALTER TABLE item_categories ENABLE ROW LEVEL SECURITY;
ALTER TABLE items ENABLE ROW LEVEL SECURITY;
ALTER TABLE company_tax_profiles ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON units USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON item_categories USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON items USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON company_tax_profiles USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Aturan pajak = data global (direktori, tanpa RLS), dikelola operator platform (PRD Pajak §5).
CREATE TABLE tax_rules (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  domain       text NOT NULL,
  key          text NOT NULL,
  value        jsonb NOT NULL,
  valid_from   date NOT NULL,
  valid_to     date,
  source_ref   text NOT NULL,
  source_url   text,
  verification text NOT NULL DEFAULT 'needs_review' CHECK (verification IN ('verified','needs_review')),
  approved_by  uuid REFERENCES accounts(id),
  approved_at  timestamptz,
  UNIQUE (domain, key, valid_from),
  CHECK (valid_to IS NULL OR valid_to >= valid_from)
);
CREATE TABLE tax_codes (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  code         text NOT NULL,
  kind         text NOT NULL CHECK (kind IN ('ppn','ppnbm','pph21','pph22','pph23','pph4_2','pph_final')),
  name         text NOT NULL,
  rate         numeric(7,4) NOT NULL CHECK (rate >= 0),         -- persen
  base_num     int NOT NULL DEFAULT 1 CHECK (base_num > 0),     -- pengali DPP (mis. 11/12) tanpa pembulatan
  base_den     int NOT NULL DEFAULT 1 CHECK (base_den > 0),
  creditable   boolean NOT NULL DEFAULT false,
  rule_id      uuid REFERENCES tax_rules(id),
  valid_from   date NOT NULL,
  valid_to     date,
  verification text NOT NULL DEFAULT 'needs_review' CHECK (verification IN ('verified','needs_review')),
  approved_by  uuid REFERENCES accounts(id),
  approved_at  timestamptz,
  UNIQUE (code, valid_from),
  CHECK (valid_to IS NULL OR valid_to >= valid_from)
);

-- Data awal: SEMUA needs_review. Nilai & tanggal belum diverifikasi konsultan pajak (PRD Pajak §16);
-- valid_from = awal set data ini, bukan tanggal berlaku peraturan.
INSERT INTO tax_rules (domain, key, value, valid_from, source_ref, verification) VALUES
  ('ppn',       'standard',        '{"rate":"12","dpp_num":11,"dpp_den":12}', '2025-01-01', 'PMK 131/2024 — PPN 12% atas DPP nilai lain 11/12', 'needs_review'),
  ('pph23',     'jasa',            '{"rate":"2"}',                            '2025-01-01', 'PPh Pasal 23 — jasa lain (periksa daftar jasa)',  'needs_review'),
  ('pph23',     'dividen_bunga',   '{"rate":"15"}',                           '2025-01-01', 'PPh Pasal 23 — dividen/bunga/royalti/hadiah',    'needs_review'),
  ('pph4_2',    'sewa_tanah_bangunan', '{"rate":"10"}',                       '2025-01-01', 'PPh Pasal 4(2) — sewa tanah/bangunan',            'needs_review'),
  ('pph_final', 'umkm',            '{"rate":"0.5"}',                          '2025-01-01', 'PP 55/2022 — PPh final UMKM',                     'needs_review');
INSERT INTO tax_codes (code, kind, name, rate, base_num, base_den, creditable, rule_id, valid_from)
  SELECT 'PPN_STD', 'ppn', 'PPN 12% (DPP nilai lain 11/12)', 12, 11, 12, true, id, '2025-01-01' FROM tax_rules WHERE domain='ppn' AND key='standard';
INSERT INTO tax_codes (code, kind, name, rate, rule_id, valid_from)
  SELECT 'PPH23_JASA', 'pph23', 'PPh 23 jasa 2%', 2, id, '2025-01-01' FROM tax_rules WHERE domain='pph23' AND key='jasa';
INSERT INTO tax_codes (code, kind, name, rate, rule_id, valid_from)
  SELECT 'PPH23_DIV', 'pph23', 'PPh 23 dividen/bunga/royalti 15%', 15, id, '2025-01-01' FROM tax_rules WHERE domain='pph23' AND key='dividen_bunga';
INSERT INTO tax_codes (code, kind, name, rate, rule_id, valid_from)
  SELECT 'PPH42_SEWA', 'pph4_2', 'PPh 4(2) sewa tanah/bangunan 10%', 10, id, '2025-01-01' FROM tax_rules WHERE domain='pph4_2';
INSERT INTO tax_codes (code, kind, name, rate, rule_id, valid_from)
  SELECT 'PPHFINAL_UMKM', 'pph_final', 'PPh final UMKM 0,5%', 0.5, id, '2025-01-01' FROM tax_rules WHERE domain='pph_final';

-- +goose Down
DROP TABLE tax_codes, tax_rules, company_tax_profiles, items, item_categories, units;
