-- +goose Up
-- Whitelabel: satu merek untuk seluruh instalasi, diatur operator. Tabel direktori (tanpa RLS), selalu tepat satu baris.
-- Teks kosong / gambar NULL = tampilan bawaan.
CREATE TABLE app_brand (
  id         boolean PRIMARY KEY DEFAULT true CHECK (id),
  name       text NOT NULL DEFAULT '',
  color      text NOT NULL DEFAULT '' CHECK (color ~ '^(#[0-9a-f]{6})?$'),
  headline   text NOT NULL DEFAULT '',
  tagline    text NOT NULL DEFAULT '',
  logo       bytea,
  favicon    bytea,
  updated_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO app_brand DEFAULT VALUES;
REVOKE INSERT, DELETE, TRUNCATE ON app_brand FROM siak_app;

-- +goose Down
DROP TABLE app_brand;
