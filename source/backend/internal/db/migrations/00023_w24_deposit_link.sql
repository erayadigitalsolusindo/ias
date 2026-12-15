-- +goose Up
-- W24: hubungkan bukti potong ke setoran yang menutupnya (satu setoran menutup banyak slip).
ALTER TABLE tax_withholding_slips ADD COLUMN deposit_id uuid REFERENCES tax_deposits(id) ON DELETE SET NULL;
CREATE INDEX ON tax_withholding_slips (company_id, deposit_id);

-- +goose Down
ALTER TABLE tax_withholding_slips DROP COLUMN deposit_id;
