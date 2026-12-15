-- +goose Up
-- W37: API publik (kunci API + HMAC + whitelist IP), webhook keluar, jurnal dari sumber luar (FR-API-01/02).

-- Tabel direktori (tanpa RLS): kunci dicari dari header sebelum perusahaan diketahui, dan worker webhook
-- lintas perusahaan. Service selalu memfilter company_id dari token.
CREATE TABLE api_keys (
  id            uuid PRIMARY KEY,
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name          text NOT NULL CHECK (name <> ''),
  key_id        text NOT NULL UNIQUE,
  secret_sealed bytea NOT NULL,
  scopes        text[] NOT NULL,
  allowed_ips   text[] NOT NULL DEFAULT '{}',  -- kosong = semua IP
  rate_per_min  int NOT NULL DEFAULT 120 CHECK (rate_per_min BETWEEN 1 AND 6000),
  created_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at    timestamptz NOT NULL DEFAULT now(),
  last_used_at  timestamptz,
  revoked_at    timestamptz
);
CREATE INDEX ON api_keys (company_id);

CREATE TABLE webhook_endpoints (
  id            uuid PRIMARY KEY,
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  url           text NOT NULL,
  secret_sealed bytea NOT NULL,
  events        text[] NOT NULL,
  active        boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON webhook_endpoints (company_id);

CREATE TABLE webhook_deliveries (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  endpoint_id     uuid NOT NULL REFERENCES webhook_endpoints(id) ON DELETE CASCADE,
  event           text NOT NULL,
  payload         jsonb NOT NULL,
  status          text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','delivered','failed')),
  attempts        int NOT NULL DEFAULT 0,
  next_attempt_at timestamptz NOT NULL DEFAULT now(),
  last_status     int,
  last_error      text,
  created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON webhook_deliveries (next_attempt_at) WHERE status = 'pending';
CREATE INDEX ON webhook_deliveries (company_id, created_at DESC);

-- Idempotensi jurnal sumber luar: (source, ref) unik per perusahaan.
CREATE TABLE external_journals (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  source     text NOT NULL,
  ref        text NOT NULL,
  journal_id uuid NOT NULL REFERENCES journals(id),
  api_key_id uuid REFERENCES api_keys(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, source, ref)
);
ALTER TABLE external_journals ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON external_journals USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE external_journals, webhook_deliveries, webhook_endpoints, api_keys;
