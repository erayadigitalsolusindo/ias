-- +goose Up
-- Role siak_app is created by deploy/initdb (needs CREATEROLE). It must NOT own tables,
-- otherwise RLS would not apply to it.
-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'siak_app') THEN
    RAISE EXCEPTION 'role siak_app missing: create it first (see source/deploy/initdb)';
  END IF;
END $$;
-- +goose StatementEnd
GRANT USAGE ON SCHEMA public TO siak_app;
ALTER DEFAULT PRIVILEGES GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO siak_app;
ALTER DEFAULT PRIVILEGES GRANT USAGE, SELECT ON SEQUENCES TO siak_app;

-- +goose Down
ALTER DEFAULT PRIVILEGES REVOKE USAGE, SELECT ON SEQUENCES FROM siak_app;
ALTER DEFAULT PRIVILEGES REVOKE SELECT, INSERT, UPDATE, DELETE ON TABLES FROM siak_app;
REVOKE USAGE ON SCHEMA public FROM siak_app;
