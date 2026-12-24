-- +goose Up
-- Perusahaan di Eraya HR yang memakai buku ini (SSO_PROVIDER=hr). Satu perusahaan HR = satu perusahaan IAS.
ALTER TABLE companies ADD COLUMN hr_company_id uuid;
CREATE UNIQUE INDEX companies_hr_company_id_key ON companies (hr_company_id);

-- +goose Down
ALTER TABLE companies DROP COLUMN hr_company_id;
