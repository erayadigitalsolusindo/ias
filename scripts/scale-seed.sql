-- Uji skala W10: satu perusahaan uji dengan :N jurnal posted (2 baris/jurnal), 3 tahun, 20 akun.
-- Jalankan sebagai pemilik pada DB UJI (siak_test), bukan DB dev. Hapus dengan scale-clean.sql.
--   psql -v N=1000000 -f scale-seed.sql
\set ON_ERROR_STOP on
\timing on
SELECT gen_random_uuid() AS cid \gset
INSERT INTO organizations (name) VALUES ('SCALE-TEST') RETURNING id AS oid \gset
INSERT INTO companies (id, organization_id, name, fiscal_year_start_month) VALUES (:'cid', :'oid', 'SCALE-TEST', 1);

INSERT INTO gl_accounts (company_id, code, name, class, is_cash_bank)
SELECT :'cid', c, 'Akun '||c, k, c = '1101' FROM (VALUES
 ('1101','asset'),('1201','asset'),('2101','liability'),('3101','equity'),('4101','revenue'),('4102','revenue'),
 ('6101','expense'),('6102','expense'),('6103','expense'),('6104','expense'),('6105','expense'),('6106','expense'),
 ('6107','expense'),('6108','expense'),('6109','expense'),('6110','expense'),('7101','other_revenue'),('8101','other_expense'),
 ('5101','cogs'),('1202','asset')) v(c,k);

INSERT INTO accounting_periods (company_id, fiscal_year, month_no, start_date, end_date)
SELECT :'cid', extract(year FROM d)::int, extract(month FROM d)::int, d::date, (d + interval '1 month - 1 day')::date
FROM generate_series('2024-01-01'::date, '2026-12-01', interval '1 month') d;

CREATE TEMP TABLE accs AS SELECT id, row_number() OVER (ORDER BY code) AS n FROM gl_accounts WHERE company_id = :'cid';

INSERT INTO journals (id, company_id, number, journal_date, memo, status, period_id, posted_at)
SELECT gen_random_uuid(), :'cid', 'JU/'||extract(year FROM d)||'/'||i, d, 'Uji skala '||i, 'posted', p.id, now()
FROM (SELECT i, ('2024-01-01'::date + (i % 1096)) AS d FROM generate_series(1, :N) i) g
JOIN accounting_periods p ON p.company_id = :'cid' AND g.d BETWEEN p.start_date AND p.end_date;

-- baris: debit ke akun (1 + i%10) + tambahan, kredit ke akun 5 (pendapatan) atau 3; nominal berbasis nomor jurnal
INSERT INTO journal_lines (journal_id, company_id, line_no, account_id, debit, credit)
SELECT j.id, :'cid', 1, (SELECT id FROM accs WHERE n = 1 + (r.i % 10)), r.amt, 0 FROM
  (SELECT id, split_part(memo,' ',3)::int AS i, ((split_part(memo,' ',3)::int % 997) + 1) * 1000 AS amt FROM journals WHERE company_id = :'cid') r
  JOIN journals j ON j.id = r.id;
INSERT INTO journal_lines (journal_id, company_id, line_no, account_id, debit, credit)
SELECT r.id, :'cid', 2, (SELECT id FROM accs WHERE n = 11 + (r.i % 5)), 0, r.amt FROM
  (SELECT id, split_part(memo,' ',3)::int AS i, ((split_part(memo,' ',3)::int % 997) + 1) * 1000 AS amt FROM journals WHERE company_id = :'cid') r;
ANALYZE journals; ANALYZE journal_lines; ANALYZE gl_accounts;
SELECT :'cid' AS company_id, (SELECT count(*) FROM journals WHERE company_id = :'cid') AS journals,
       (SELECT count(*) FROM journal_lines WHERE company_id = :'cid') AS lines;
