-- +goose Up
-- W5: jenis jurnal (general/opening/reversal), jurnal balik tertaut, templat jurnal.

ALTER TABLE journals
  ADD COLUMN kind        text NOT NULL DEFAULT 'general' CHECK (kind IN ('general','opening','reversal')),
  ADD COLUMN reverses_id uuid REFERENCES journals(id),
  ADD COLUMN fiscal_year int,                -- hanya jurnal opening: tahun buku yang dibuka
  ADD CONSTRAINT journals_kind_link CHECK ((kind = 'reversal') = (reverses_id IS NOT NULL) AND (kind = 'opening') = (fiscal_year IS NOT NULL));
-- satu jurnal hanya boleh dibalik sekali (draf pembalik ikut dihitung); satu jurnal pembuka per tahun buku
CREATE UNIQUE INDEX journals_reverses_once ON journals (reverses_id) WHERE reverses_id IS NOT NULL;
CREATE UNIQUE INDEX journals_opening_once ON journals (company_id, fiscal_year) WHERE kind = 'opening';

CREATE TABLE journal_templates (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL CHECK (name <> ''),
  memo       text NOT NULL DEFAULT '',
  created_by uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, name)
);

CREATE TABLE journal_template_lines (
  id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  template_id uuid NOT NULL REFERENCES journal_templates(id) ON DELETE CASCADE,
  company_id  uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  line_no     int  NOT NULL,
  account_id  uuid NOT NULL REFERENCES gl_accounts(id),
  side        text NOT NULL CHECK (side IN ('debit','credit')),
  amount      numeric(18,2) NOT NULL DEFAULT 0 CHECK (amount >= 0), -- 0 = diisi saat dipakai
  memo        text NOT NULL DEFAULT '',
  UNIQUE (template_id, line_no)
);

ALTER TABLE journal_templates ENABLE ROW LEVEL SECURITY;
ALTER TABLE journal_template_lines ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON journal_templates USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON journal_template_lines USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE journal_template_lines, journal_templates;
DROP INDEX journals_opening_once, journals_reverses_once;
ALTER TABLE journals DROP CONSTRAINT journals_kind_link, DROP COLUMN fiscal_year, DROP COLUMN reverses_id, DROP COLUMN kind;
