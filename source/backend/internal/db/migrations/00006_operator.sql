-- +goose Up
-- W6: peran operator platform (tabel direktori, tanpa RLS), audit operator append-only, penangguhan perusahaan.

CREATE TABLE platform_operators (
  account_id uuid PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now()
);
-- Peran operator hanya diberi lewat SQL pemilik (lihat docs/AKUN-DEV.md): aplikasi tidak bisa mengangkat dirinya.
REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON platform_operators FROM siak_app;

CREATE TABLE operator_audit (
  id         bigserial PRIMARY KEY,
  account_id uuid REFERENCES accounts(id) ON DELETE SET NULL,
  action     text NOT NULL,
  target     text NOT NULL DEFAULT '',
  detail     jsonb NOT NULL DEFAULT '{}',
  at         timestamptz NOT NULL DEFAULT now()
);
REVOKE UPDATE, DELETE, TRUNCATE ON operator_audit FROM siak_app;

-- /readyz memeriksa versi migration sebagai siak_app.
GRANT SELECT ON goose_db_version TO siak_app;

ALTER TABLE companies ADD COLUMN suspended_at timestamptz;

-- +goose Down
ALTER TABLE companies DROP COLUMN suspended_at;
DROP TABLE operator_audit, platform_operators;
