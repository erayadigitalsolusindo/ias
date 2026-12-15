-- +goose Up
-- COA, periode, nomor dokumen, jurnal. Semua bertenant (company_id + RLS).

CREATE TABLE gl_accounts (
  id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id    uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code          text NOT NULL CHECK (code <> ''),
  name          text NOT NULL CHECK (name <> ''),
  class         text NOT NULL CHECK (class IN ('asset','liability','equity','revenue','cogs','expense','other_revenue','other_expense')),
  parent_id     uuid REFERENCES gl_accounts(id),
  is_group      boolean NOT NULL DEFAULT false,
  is_cash_bank  boolean NOT NULL DEFAULT false,
  active        boolean NOT NULL DEFAULT true,
  created_at    timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, code),
  CHECK (NOT (is_group AND is_cash_bank))
);
CREATE INDEX ON gl_accounts (company_id, parent_id);

CREATE TABLE accounting_periods (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  fiscal_year int  NOT NULL,                 -- tahun kalender saat tahun buku dimulai
  month_no    smallint NOT NULL CHECK (month_no BETWEEN 1 AND 12), -- urutan 1..12 dalam tahun buku
  start_date  date NOT NULL,
  end_date    date NOT NULL,
  status      text NOT NULL DEFAULT 'open' CHECK (status IN ('open','closed')),
  UNIQUE (company_id, fiscal_year, month_no),
  UNIQUE (company_id, start_date),
  CHECK (end_date >= start_date)
);

CREATE TABLE doc_sequences (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  doc_type   text NOT NULL,
  year       int  NOT NULL,
  prefix     text NOT NULL,
  last_no    int  NOT NULL DEFAULT 0,
  PRIMARY KEY (company_id, doc_type, year)
);

CREATE TABLE journals (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number       text,                         -- diberikan saat posting
  journal_date date NOT NULL,
  memo         text NOT NULL DEFAULT '',
  status       text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft','posted')),
  period_id    uuid REFERENCES accounting_periods(id),
  created_by   uuid REFERENCES accounts(id) ON DELETE SET NULL,
  posted_by    uuid REFERENCES accounts(id) ON DELETE SET NULL,
  posted_at    timestamptz,
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK ((status = 'posted') = (number IS NOT NULL AND posted_at IS NOT NULL AND period_id IS NOT NULL))
);
CREATE INDEX ON journals (company_id, journal_date DESC, id DESC);

CREATE TABLE journal_lines (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  journal_id uuid NOT NULL REFERENCES journals(id) ON DELETE CASCADE,
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  line_no    int  NOT NULL,
  account_id uuid NOT NULL REFERENCES gl_accounts(id),
  debit      numeric(18,2) NOT NULL DEFAULT 0 CHECK (debit >= 0),
  credit     numeric(18,2) NOT NULL DEFAULT 0 CHECK (credit >= 0),
  memo       text NOT NULL DEFAULT '',
  CHECK ((debit > 0) <> (credit > 0)),       -- tepat satu sisi terisi
  UNIQUE (journal_id, line_no)
);
CREATE INDEX ON journal_lines (company_id, account_id);

ALTER TABLE gl_accounts ENABLE ROW LEVEL SECURITY;
ALTER TABLE accounting_periods ENABLE ROW LEVEL SECURITY;
ALTER TABLE doc_sequences ENABLE ROW LEVEL SECURITY;
ALTER TABLE journals ENABLE ROW LEVEL SECURITY;
ALTER TABLE journal_lines ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant ON gl_accounts USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON accounting_periods USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON doc_sequences USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- Jurnal posted immutable di tingkat DB: INSERT hanya draf; UPDATE/DELETE hanya baris draf
-- (UPDATE boleh menghasilkan 'posted' = posting). Baris jurnal hanya berubah selama induknya draf.
CREATE POLICY j_read   ON journals FOR SELECT USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY j_insert ON journals FOR INSERT WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid AND status = 'draft');
CREATE POLICY j_update ON journals FOR UPDATE USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid AND status = 'draft')
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY j_delete ON journals FOR DELETE USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid AND status = 'draft');

CREATE POLICY jl_read   ON journal_lines FOR SELECT USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY jl_insert ON journal_lines FOR INSERT WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid
  AND EXISTS (SELECT 1 FROM journals j WHERE j.id = journal_id AND j.status = 'draft'));
CREATE POLICY jl_update ON journal_lines FOR UPDATE USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid
  AND EXISTS (SELECT 1 FROM journals j WHERE j.id = journal_id AND j.status = 'draft'))
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY jl_delete ON journal_lines FOR DELETE USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid
  AND EXISTS (SELECT 1 FROM journals j WHERE j.id = journal_id AND j.status = 'draft'));

-- +goose Down
DROP TABLE journal_lines, journals, doc_sequences, accounting_periods, gl_accounts;
