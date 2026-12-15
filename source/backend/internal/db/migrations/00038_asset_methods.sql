-- +goose Up
-- Metode penyusutan komersial: tambah double_declining (200%/umur, beralih ke garis lurus) dan sum_of_years.
ALTER TABLE fixed_assets DROP CONSTRAINT fixed_assets_method_check;
ALTER TABLE fixed_assets ADD CONSTRAINT fixed_assets_method_check
  CHECK (method IN ('straight_line', 'declining_balance', 'double_declining', 'sum_of_years'));

-- +goose Down
ALTER TABLE fixed_assets DROP CONSTRAINT fixed_assets_method_check;
ALTER TABLE fixed_assets ADD CONSTRAINT fixed_assets_method_check CHECK (method IN ('straight_line', 'declining_balance'));
