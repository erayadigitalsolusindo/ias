-- +goose Up
-- Anggota dan logout yang diatur sistem SSO lewat API publik (scope members:write).
-- sso_issuer/sso_sid: asal sesi SSO; sso_sid = klaim sid id_token (sesi di server SSO).
ALTER TABLE auth_sessions ADD COLUMN sso_issuer text, ADD COLUMN sso_sid text;

-- pending: tautan dibuat lewat API dan belum dibuktikan id_token (lihat auth.ResolveSSO).
ALTER TABLE account_identities ADD COLUMN pending boolean NOT NULL DEFAULT false;

-- Sesi lama: issuer-nya pasti bila akun hanya punya identitas dari satu issuer.
UPDATE auth_sessions s SET sso_issuer = i.issuer
FROM (SELECT account_id, min(issuer) AS issuer FROM account_identities GROUP BY account_id HAVING count(DISTINCT issuer) = 1) i
WHERE i.account_id = s.account_id AND s.method = 'eraya';

-- Sesi server SSO yang sudah berakhir: id_token yang terbit sesaat sebelumnya tidak boleh membuka sesi baru.
-- Tabel direktori seperti auth_sessions (tanpa RLS); baris lama dibuang oleh auth.EndSSO.
CREATE TABLE sso_ended_sessions (
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  issuer     text NOT NULL,
  sid        text NOT NULL,
  ended_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (account_id, issuer, sid)
);

-- +goose Down
DROP TABLE sso_ended_sessions;
DELETE FROM account_identities WHERE pending;
ALTER TABLE account_identities DROP COLUMN pending;
ALTER TABLE auth_sessions DROP COLUMN sso_sid, DROP COLUMN sso_issuer;
