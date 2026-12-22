-- +goose Up
-- Tingkat akses platform: super (di atas semuanya, hanya lewat SQL pemilik), platform (seluruh instalasi), org (satu organisasi).
ALTER TABLE platform_operators
  ADD COLUMN level text NOT NULL DEFAULT 'platform' CHECK (level IN ('super','platform','org')),
  ADD COLUMN organization_id uuid REFERENCES organizations(id) ON DELETE CASCADE,
  ADD CONSTRAINT platform_operators_scope CHECK ((level = 'org') = (organization_id IS NOT NULL));

-- Aplikasi boleh mengangkat dan mencabut, tetapi tidak pernah menyentuh super user.
GRANT INSERT, DELETE ON platform_operators TO siak_app;
ALTER TABLE platform_operators ENABLE ROW LEVEL SECURITY;
CREATE POLICY op_read ON platform_operators FOR SELECT USING (true);
CREATE POLICY op_grant ON platform_operators FOR INSERT WITH CHECK (level <> 'super');
CREATE POLICY op_revoke ON platform_operators FOR DELETE USING (level <> 'super');

-- Penangguhan oleh platform tidak boleh dibuka pengelola organisasi.
ALTER TABLE companies ADD COLUMN suspended_by_org boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE companies DROP COLUMN suspended_by_org;
DROP POLICY op_read ON platform_operators;
DROP POLICY op_grant ON platform_operators;
DROP POLICY op_revoke ON platform_operators;
ALTER TABLE platform_operators DISABLE ROW LEVEL SECURITY;
REVOKE INSERT, DELETE ON platform_operators FROM siak_app;
DELETE FROM platform_operators WHERE level = 'org';
ALTER TABLE platform_operators DROP CONSTRAINT platform_operators_scope, DROP COLUMN organization_id, DROP COLUMN level;
