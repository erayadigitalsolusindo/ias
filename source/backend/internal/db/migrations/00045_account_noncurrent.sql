-- +goose Up
-- Penanda tidak lancar (aset) / jangka panjang (kewajiban) untuk neraca. Pada akun induk, berlaku untuk semua akun di bawahnya.
ALTER TABLE gl_accounts ADD COLUMN noncurrent boolean NOT NULL DEFAULT false
  CONSTRAINT gl_accounts_noncurrent_class CHECK (NOT noncurrent OR class IN ('asset','liability'));

-- +goose Down
ALTER TABLE gl_accounts DROP COLUMN noncurrent;
