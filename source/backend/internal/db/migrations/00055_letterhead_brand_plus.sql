-- +goose Up
-- Kop dokumen per perusahaan: dipakai di faktur dan laporan cetak.
CREATE TABLE company_letterheads (
  company_id   uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  address      text NOT NULL DEFAULT '',
  contact      text NOT NULL DEFAULT '',
  signer_name  text NOT NULL DEFAULT '',
  signer_title text NOT NULL DEFAULT '',
  logo         bytea,
  signature    bytea
);
ALTER TABLE company_letterheads ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON company_letterheads
  USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Whitelabel lanjutan: jejak Eraya, kontak bantuan, dan latar halaman login.
ALTER TABLE app_brand
  ADD COLUMN hide_sso    boolean NOT NULL DEFAULT false,
  ADD COLUMN hide_docs   boolean NOT NULL DEFAULT false,
  ADD COLUMN whatsapp    text NOT NULL DEFAULT '',
  ADD COLUMN email       text NOT NULL DEFAULT '',
  ADD COLUMN terms_url   text NOT NULL DEFAULT '',
  ADD COLUMN privacy_url text NOT NULL DEFAULT '',
  ADD COLUMN login_bg    bytea;

-- +goose Down
ALTER TABLE app_brand DROP COLUMN login_bg, DROP COLUMN privacy_url, DROP COLUMN terms_url, DROP COLUMN email, DROP COLUMN whatsapp, DROP COLUMN hide_docs, DROP COLUMN hide_sso;
DROP TABLE company_letterheads;
