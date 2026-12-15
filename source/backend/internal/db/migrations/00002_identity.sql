-- +goose Up
CREATE TABLE accounts (
  id                uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email             text NOT NULL,
  name              text NOT NULL,
  password_hash     text,                       -- NULL = akun hanya lewat SSO
  email_verified_at timestamptz,
  totp_secret       bytea,                      -- terenkripsi AES-GCM
  totp_enabled_at   timestamptz,
  status            text NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
  created_at        timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX accounts_email_key ON accounts (lower(email));

CREATE TABLE account_identities (
  issuer     text NOT NULL,
  sub        text NOT NULL,
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (issuer, sub)
);
CREATE INDEX ON account_identities (account_id);

CREATE TABLE recovery_codes (
  id         bigserial PRIMARY KEY,
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  code_hash  text NOT NULL,
  used_at    timestamptz
);
CREATE INDEX ON recovery_codes (account_id);

CREATE TABLE auth_sessions (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  account_id   uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  refresh_hash text NOT NULL UNIQUE,
  method       text NOT NULL CHECK (method IN ('password','eraya')),
  created_at   timestamptz NOT NULL DEFAULT now(),
  expires_at   timestamptz NOT NULL,
  revoked_at   timestamptz
);
CREATE INDEX ON auth_sessions (account_id);

CREATE TABLE email_tokens (
  token_hash text PRIMARY KEY,
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  purpose    text NOT NULL CHECK (purpose IN ('verify','reset')),
  expires_at timestamptz NOT NULL,
  used_at    timestamptz
);

-- Model organisasi/perusahaan. Matriks hak akses & RLS per company_id menyusul di W3.
CREATE TABLE organizations (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  name       text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE memberships (
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  account_id      uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  role            text NOT NULL CHECK (role IN ('owner','admin','member')),
  PRIMARY KEY (organization_id, account_id)
);
CREATE TABLE companies (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name            text NOT NULL,
  npwp            text,                         -- opsional
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE company_members (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id uuid NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
  role       text NOT NULL,                     -- diganti relasi ke tabel peran di W3
  PRIMARY KEY (company_id, account_id)
);

-- +goose Down
DROP TABLE company_members, companies, memberships, organizations, email_tokens, auth_sessions, recovery_codes, account_identities, accounts;
