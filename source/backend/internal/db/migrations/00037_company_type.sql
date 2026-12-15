-- +goose Up
-- Tipe perusahaan: single (COA sendiri) atau group (anggota grup; COA bawaan terkunci, lihat ApplyTemplate).
ALTER TABLE companies
  ADD COLUMN company_type text NOT NULL DEFAULT 'single' CHECK (company_type IN ('single','group')),
  ADD COLUMN group_company_name text,
  ADD CONSTRAINT companies_group_name CHECK ((company_type = 'group') = (group_company_name IS NOT NULL AND group_company_name <> ''));

-- +goose Down
ALTER TABLE companies DROP CONSTRAINT companies_group_name, DROP COLUMN group_company_name, DROP COLUMN company_type;
