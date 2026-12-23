-- +goose Up
-- SSO_PROVIDER=hr: akun yang tetap boleh memakai sandi lokal walau tertaut ke Eraya HR, yaitu pemilik perusahaan (jalan
-- masuk darurat bila HR mati) dan pengelola platform. SECURITY DEFINER karena roles dibatasi RLS per perusahaan.
-- +goose StatementBegin
CREATE FUNCTION keeps_local_password(p_account uuid) RETURNS boolean
LANGUAGE sql STABLE SECURITY DEFINER SET search_path = public, pg_temp AS $$
  SELECT EXISTS (SELECT 1 FROM company_members m JOIN roles r ON r.id = m.role_id
      WHERE m.account_id = p_account AND r.key = 'owner' AND m.support_until IS NULL)
    OR EXISTS (SELECT 1 FROM platform_operators WHERE account_id = p_account)
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION keeps_local_password(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION keeps_local_password(uuid) TO siak_app;

-- +goose Down
DROP FUNCTION keeps_local_password(uuid);
