-- +goose Up
-- Perangkat yang boleh dipakai anggota untuk masuk ke perusahaan ini. Bawaan: semua.
ALTER TABLE company_members ADD COLUMN platforms text[] NOT NULL DEFAULT '{desktop,web,mobile}'
  CONSTRAINT company_members_platforms_valid CHECK (cardinality(platforms) > 0 AND platforms <@ '{desktop,web,mobile}'::text[]);

-- +goose Down
ALTER TABLE company_members DROP COLUMN platforms;
