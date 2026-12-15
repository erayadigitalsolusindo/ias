-- +goose Up
-- company_members.role_id menggantikan role text; peran per perusahaan (tabel bertenant, RLS).
ALTER TABLE company_members DROP COLUMN role;
ALTER TABLE company_members ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();

ALTER TABLE companies
  ADD COLUMN is_pkp boolean NOT NULL DEFAULT false,
  ADD COLUMN fiscal_year_start_month smallint NOT NULL DEFAULT 1 CHECK (fiscal_year_start_month BETWEEN 1 AND 12),
  ADD CONSTRAINT companies_pkp_needs_npwp CHECK (NOT is_pkp OR npwp IS NOT NULL);

CREATE TABLE roles (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  key        text NOT NULL,
  system     boolean NOT NULL DEFAULT true,   -- owner tidak dapat diubah
  UNIQUE (company_id, key)
);
CREATE TABLE role_permissions (
  role_id    uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  module     text NOT NULL,
  action     text NOT NULL,
  PRIMARY KEY (role_id, module, action)
);
ALTER TABLE company_members ADD COLUMN role_id uuid NOT NULL REFERENCES roles(id);
CREATE INDEX ON company_members (account_id);

CREATE TABLE company_onboarding (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  step       text NOT NULL CHECK (step IN ('business','coa','bank','period')),
  done_at    timestamptz,
  PRIMARY KEY (company_id, step)
);

CREATE TABLE activity_log (
  id         bigserial PRIMARY KEY,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id uuid REFERENCES accounts(id) ON DELETE SET NULL,
  action     text NOT NULL,
  entity     text NOT NULL,
  entity_id  text NOT NULL DEFAULT '',
  detail     jsonb NOT NULL DEFAULT '{}',
  at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON activity_log (company_id, id DESC);

-- Direktori (dicari per akun/token, bukan oleh company_id sesi): tanpa RLS, dijaga service.
CREATE TABLE invitations (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  email       text NOT NULL,
  role_id     uuid NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
  token_hash  text NOT NULL UNIQUE,
  invited_by  uuid REFERENCES accounts(id) ON DELETE SET NULL,
  expires_at  timestamptz NOT NULL,
  accepted_at timestamptz,
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON invitations (company_id);

ALTER TABLE auth_sessions ADD COLUMN company_id uuid REFERENCES companies(id) ON DELETE SET NULL;

-- RLS pada tabel bertenant. NULLIF: koneksi pool yang pernah dipakai menyimpan '' (bukan NULL).
ALTER TABLE roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE role_permissions ENABLE ROW LEVEL SECURITY;
ALTER TABLE company_onboarding ENABLE ROW LEVEL SECURITY;
ALTER TABLE activity_log ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON roles USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON role_permissions USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON company_onboarding USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
-- Log aktivitas append-only: hanya SELECT & INSERT (hak UPDATE/DELETE dicabut dan tanpa policy).
CREATE POLICY tenant_read ON activity_log FOR SELECT USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant_insert ON activity_log FOR INSERT WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
REVOKE UPDATE, DELETE, TRUNCATE ON activity_log FROM siak_app;

-- +goose Down
ALTER TABLE auth_sessions DROP COLUMN company_id;
DROP TABLE invitations, activity_log, company_onboarding;
ALTER TABLE company_members DROP COLUMN role_id;
DROP TABLE role_permissions, roles;
ALTER TABLE companies DROP CONSTRAINT companies_pkp_needs_npwp, DROP COLUMN fiscal_year_start_month, DROP COLUMN is_pkp;
ALTER TABLE company_members DROP COLUMN created_at;
ALTER TABLE company_members ADD COLUMN role text NOT NULL DEFAULT 'member';
