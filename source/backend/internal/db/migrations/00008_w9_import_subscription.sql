-- +goose Up
-- W9: master imports (customers/suppliers) and subscriptions (plans, trial, invoices).
-- plans & subscriptions are directory tables (organization level, no company_id, no RLS):
-- access is guarded in the service by organization role. partners is tenant data (RLS).

CREATE TABLE plans (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  key            text NOT NULL UNIQUE,
  name           text NOT NULL,
  price          numeric(18,2) NOT NULL DEFAULT 0 CHECK (price >= 0),   -- per period, IDR
  period_months  smallint NOT NULL DEFAULT 1 CHECK (period_months BETWEEN 1 AND 120),
  max_companies  int NOT NULL DEFAULT 1 CHECK (max_companies >= 0),      -- 0 = tanpa batas
  max_users      int NOT NULL DEFAULT 1 CHECK (max_users >= 0),          -- 0 = tanpa batas
  features       jsonb NOT NULL DEFAULT '[]',
  active         boolean NOT NULL DEFAULT true,
  sort           int NOT NULL DEFAULT 0,
  created_at     timestamptz NOT NULL DEFAULT now()
);

-- Paket awal. Operator dapat mengubah/menambah lewat panel; baris tidak dihapus (dinonaktifkan).
INSERT INTO plans (key, name, price, period_months, max_companies, max_users, features, sort) VALUES
  ('trial',     'Uji coba 30 hari', 0,      1, 3,  5,  '["akuntansi inti","laporan"]', 0),
  ('dasar',     'Dasar',            333000, 1, 1,  1,  '["akuntansi inti","laporan","kas & bank"]', 10),
  ('konsultan', 'Konsultan',        333000, 1, 10, 20, '["akuntansi inti","laporan","kas & bank","multi perusahaan"]', 20);

CREATE TABLE subscriptions (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL UNIQUE REFERENCES organizations(id) ON DELETE CASCADE,
  plan_id         uuid NOT NULL REFERENCES plans(id),
  status          text NOT NULL CHECK (status IN ('trial','active','past_due','canceled')),
  trial_ends_at   timestamptz,
  period_start    date,
  period_end      date,
  created_at      timestamptz NOT NULL DEFAULT now(),
  updated_at      timestamptz NOT NULL DEFAULT now()
);

CREATE SEQUENCE subscription_invoice_no;

CREATE TABLE subscription_invoices (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id    uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  number             text NOT NULL UNIQUE,
  issued_at          date NOT NULL DEFAULT current_date,
  due_at             date NOT NULL,
  amount             numeric(18,2) NOT NULL CHECK (amount >= 0),
  status             text NOT NULL DEFAULT 'issued' CHECK (status IN ('issued','paid','void')),
  plan_id            uuid REFERENCES plans(id),
  months             smallint NOT NULL DEFAULT 1 CHECK (months BETWEEN 1 AND 120),
  paid_at            timestamptz,
  provider           text NOT NULL DEFAULT '',
  provider_ref       text NOT NULL DEFAULT '',
  payment_code       text NOT NULL DEFAULT '',
  payment_expires_at timestamptz,
  created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON subscription_invoices (organization_id, issued_at DESC);

CREATE TABLE partners (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind       text NOT NULL CHECK (kind IN ('customer','supplier')),
  code       text NOT NULL,
  name       text NOT NULL,
  npwp       text,
  email      text,
  phone      text,
  address    text,
  active     boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, kind, code)
);

ALTER TABLE partners ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON partners USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE partners;
DROP TABLE subscription_invoices;
DROP SEQUENCE subscription_invoice_no;
DROP TABLE subscriptions;
DROP TABLE plans;
