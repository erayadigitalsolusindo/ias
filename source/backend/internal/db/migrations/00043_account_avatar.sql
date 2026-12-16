-- +goose Up
-- Foto profil: JPEG persegi kecil hasil potongan di peramban (batas ukuran diperiksa service).
ALTER TABLE accounts ADD COLUMN avatar bytea;

-- +goose Down
ALTER TABLE accounts DROP COLUMN avatar;
