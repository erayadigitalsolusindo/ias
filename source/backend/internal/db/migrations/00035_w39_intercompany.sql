-- +goose Up
-- FR-CO-12: partner afiliasi = pelanggan/pemasok yang merupakan perusahaan saudara (satu organisasi). Dipakai eliminasi laporan gabungan.
-- Satu organisasi dijaga di service (partners bertenant; companies tabel direktori).
ALTER TABLE partners ADD COLUMN affiliate_company_id uuid REFERENCES companies(id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE partners DROP COLUMN affiliate_company_id;
