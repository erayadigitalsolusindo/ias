-- +goose Up
-- W20: pemotongan PPh saat pembayaran jasa (PPh 23/4(2)). Nilai kas keluar = pembayaran − PPh;
-- sisanya menjadi utang PPh di akun kewajiban. Nilai valas dikecualikan (hanya IDR).

ALTER TABLE purchase_settings ADD COLUMN pph_account_id uuid REFERENCES gl_accounts(id);

ALTER TABLE purchase_payments
  ADD COLUMN pph_code       text,
  ADD COLUMN pph_rate       numeric(10,4),
  ADD COLUMN pph_base       numeric(18,2),
  ADD COLUMN pph_amount     numeric(18,2) NOT NULL DEFAULT 0,
  ADD COLUMN pph_account_id uuid REFERENCES gl_accounts(id);

-- +goose Down
ALTER TABLE purchase_payments
  DROP COLUMN pph_code,
  DROP COLUMN pph_rate,
  DROP COLUMN pph_base,
  DROP COLUMN pph_amount,
  DROP COLUMN pph_account_id;
ALTER TABLE purchase_settings DROP COLUMN pph_account_id;
