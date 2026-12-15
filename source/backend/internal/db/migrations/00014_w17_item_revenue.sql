-- +goose Up
-- Akun pendapatan per barang/jasa (opsional); kosong = akun pendapatan bawaan pengaturan penjualan.
ALTER TABLE items ADD COLUMN revenue_account_id uuid REFERENCES gl_accounts(id);

-- +goose Down
ALTER TABLE items DROP COLUMN revenue_account_id;
