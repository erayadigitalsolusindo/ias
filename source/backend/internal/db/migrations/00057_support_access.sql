-- +goose Up
-- Akses dukungan: super user menjadi anggota sementara. Baris yang lewat waktu, atau yang super user-nya dicabut,
-- tidak terlihat oleh aplikasi, jadi semua pemeriksaan keanggotaan ikut menolaknya.
ALTER TABLE company_members ADD COLUMN support_until timestamptz; -- NULL = anggota biasa
ALTER TABLE company_members ENABLE ROW LEVEL SECURITY;
CREATE POLICY live ON company_members USING (support_until IS NULL OR (support_until > now()
  AND EXISTS (SELECT 1 FROM platform_operators p WHERE p.account_id = company_members.account_id AND p.level = 'super'))) WITH CHECK (true);

-- +goose StatementBegin
-- Membersihkan baris yang sudah tersembunyi; dipanggil sebelum menambah anggota agar tidak bentrok dengan baris lama.
CREATE FUNCTION purge_support(p_account uuid) RETURNS void
LANGUAGE sql SECURITY DEFINER SET search_path = public AS $$
  DELETE FROM company_members m WHERE m.account_id = p_account AND m.support_until IS NOT NULL AND (m.support_until <= now()
    OR NOT EXISTS (SELECT 1 FROM platform_operators p WHERE p.account_id = m.account_id AND p.level = 'super'))
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION purge_support(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION purge_support(uuid) TO siak_app;

-- +goose Down
DROP FUNCTION purge_support(uuid);
DELETE FROM company_members WHERE support_until IS NOT NULL;
DROP POLICY live ON company_members;
ALTER TABLE company_members DISABLE ROW LEVEL SECURITY;
ALTER TABLE company_members DROP COLUMN support_until;
