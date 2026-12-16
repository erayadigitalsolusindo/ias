-- +goose Up
-- Danger Zone (bersihkan data per modul) dan templat COA milik perusahaan.

-- Alokasi uang muka membuat jurnal sendiri; tanpa tautan ini jurnalnya tertinggal saat modulnya dibersihkan.
ALTER TABLE sales_allocations ADD COLUMN journal_id uuid REFERENCES journals(id);
ALTER TABLE purchase_allocations ADD COLUMN journal_id uuid REFERENCES journals(id);
-- Data lama: dipasangkan lewat memo otomatis, tanggal, dan jumlah (baris piutang = kredit baris 2, baris utang = debit baris 1).
WITH a AS (SELECT id, company_id, alloc_date, amount, row_number() OVER (PARTITION BY company_id, alloc_date, amount ORDER BY id) n FROM sales_allocations),
     j AS (SELECT j.id, j.company_id, j.journal_date, l.credit AS amount, row_number() OVER (PARTITION BY j.company_id, j.journal_date, l.credit ORDER BY j.id) n
           FROM journals j JOIN journal_lines l ON l.journal_id = j.id AND l.line_no = 2 WHERE j.memo = 'Alokasi uang muka' AND j.kind = 'general' AND j.status = 'posted')
UPDATE sales_allocations s SET journal_id = j.id FROM a JOIN j ON j.company_id = a.company_id AND j.journal_date = a.alloc_date AND j.amount = a.amount AND j.n = a.n WHERE s.id = a.id;
WITH a AS (SELECT id, company_id, alloc_date, amount, row_number() OVER (PARTITION BY company_id, alloc_date, amount ORDER BY id) n FROM purchase_allocations),
     j AS (SELECT j.id, j.company_id, j.journal_date, l.debit AS amount, row_number() OVER (PARTITION BY j.company_id, j.journal_date, l.debit ORDER BY j.id) n
           FROM journals j JOIN journal_lines l ON l.journal_id = j.id AND l.line_no = 1 WHERE j.memo = 'Alokasi uang muka pembelian' AND j.kind = 'general' AND j.status = 'posted')
UPDATE purchase_allocations s SET journal_id = j.id FROM a JOIN j ON j.company_id = a.company_id AND j.journal_date = a.alloc_date AND j.amount = a.amount AND j.n = a.n WHERE s.id = a.id;

-- Tanpa indeks ini, menghapus N jurnal memindai penuh tiap tabel perujuk sebanyak N kali.
-- +goose StatementBegin
DO $$ DECLARE r record; BEGIN
  FOR r IN SELECT c.conrelid::regclass AS t, a.attname AS col FROM pg_constraint c JOIN pg_attribute a ON a.attrelid = c.conrelid AND a.attnum = c.conkey[1]
    WHERE c.contype = 'f' AND c.confrelid = 'journals'::regclass AND NOT EXISTS (SELECT 1 FROM pg_index i WHERE i.indrelid = c.conrelid AND i.indkey[0] = a.attnum)
  LOOP
    EXECUTE format('CREATE INDEX %I ON %s (%I)', replace(r.t::text, '.', '_') || '_' || r.col || '_fk', r.t, r.col);
  END LOOP;
END $$;
-- +goose StatementEnd

-- Aplikasi (siak_app) tetap tidak bisa menghapus jurnal posted maupun mutasi stok secara langsung. Hanya dua fungsi ini,
-- milik pemilik tabel, yang bisa; keduanya terbatas pada perusahaan di app.company_id. Aturan siapa/kapan ada di ledger/clear.go.
-- +goose StatementBegin
CREATE FUNCTION clear_journals(ids uuid[]) RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
  WITH d AS (DELETE FROM journals WHERE id = ANY(ids) AND company_id = NULLIF(current_setting('app.company_id', true), '')::uuid RETURNING 1) SELECT count(*) FROM d
$$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION clear_stock_moves(sources text[]) RETURNS bigint LANGUAGE sql SECURITY DEFINER SET search_path = public, pg_temp AS $$
  WITH d AS (DELETE FROM stock_moves WHERE source_type = ANY(sources) AND company_id = NULLIF(current_setting('app.company_id', true), '')::uuid RETURNING 1) SELECT count(*) FROM d
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION clear_journals(uuid[]), clear_stock_moves(text[]) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION clear_journals(uuid[]), clear_stock_moves(text[]) TO siak_app;

CREATE TABLE coa_templates (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  name       text NOT NULL CHECK (name <> ''),
  accounts   jsonb NOT NULL,   -- salinan lepas dari gl_accounts; induk dirujuk lewat kode
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, name)
);
ALTER TABLE coa_templates ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON coa_templates USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE coa_templates;
DROP FUNCTION clear_journals(uuid[]), clear_stock_moves(text[]);
ALTER TABLE sales_allocations DROP COLUMN journal_id;
ALTER TABLE purchase_allocations DROP COLUMN journal_id;
