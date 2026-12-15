-- +goose Up
-- W10: jurnal penutup tahun (kind=closing), pemegang saham + ekuitas, COA grup + pemetaan akun.

-- Jurnal penutup: satu per tahun buku, fiscal_year terisi (seperti opening).
ALTER TABLE journals DROP CONSTRAINT journals_kind_check;
ALTER TABLE journals DROP CONSTRAINT journals_kind_link;
ALTER TABLE journals
  ADD CONSTRAINT journals_kind_check CHECK (kind IN ('general','opening','reversal','closing')),
  ADD CONSTRAINT journals_kind_link CHECK ((kind = 'reversal') = (reverses_id IS NOT NULL) AND (kind IN ('opening','closing')) = (fiscal_year IS NOT NULL));
CREATE UNIQUE INDEX journals_closing_once ON journals (company_id, fiscal_year) WHERE kind = 'closing';

-- Pemegang saham / pemilik (bertenant).
CREATE TABLE shareholders (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL CHECK (name <> ''),
  shares     bigint NOT NULL DEFAULT 0 CHECK (shares >= 0),
  active     boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, name)
);

-- Sub-ledger ekuitas: tiap baris tertaut ke jurnal posted yang dibuatnya.
CREATE TABLE equity_entries (
  id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id     uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  shareholder_id uuid NOT NULL REFERENCES shareholders(id),
  kind           text NOT NULL CHECK (kind IN ('capital','draw','dividend','loan_in','loan_repay')),
  entry_date     date NOT NULL,
  amount         numeric(18,2) NOT NULL CHECK (amount > 0),
  journal_id     uuid NOT NULL REFERENCES journals(id),
  created_at     timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON equity_entries (company_id, shareholder_id);

ALTER TABLE shareholders ENABLE ROW LEVEL SECURITY;
ALTER TABLE equity_entries ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON shareholders USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON equity_entries USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- COA grup + pemetaan: tabel direktori tingkat organisasi (tanpa RLS), dijaga service.
CREATE TABLE group_accounts (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  code            text NOT NULL CHECK (code <> ''),
  name            text NOT NULL CHECK (name <> ''),
  class           text NOT NULL CHECK (class IN ('asset','liability','equity','revenue','cogs','expense','other_revenue','other_expense')),
  UNIQUE (organization_id, code)
);

CREATE TABLE group_account_map (
  account_id       uuid PRIMARY KEY REFERENCES gl_accounts(id) ON DELETE CASCADE,
  group_account_id uuid NOT NULL REFERENCES group_accounts(id) ON DELETE CASCADE
);

-- +goose Down
DROP TABLE group_account_map, group_accounts, equity_entries, shareholders;
DROP INDEX journals_closing_once;
ALTER TABLE journals DROP CONSTRAINT journals_kind_link, DROP CONSTRAINT journals_kind_check;
ALTER TABLE journals
  ADD CONSTRAINT journals_kind_check CHECK (kind IN ('general','opening','reversal')),
  ADD CONSTRAINT journals_kind_link CHECK ((kind = 'reversal') = (reverses_id IS NOT NULL) AND (kind = 'opening') = (fiscal_year IS NOT NULL));
