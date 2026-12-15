\set ON_ERROR_STOP on
BEGIN;
SELECT set_config('app.company_id', 'b30dd6ac-e20b-4c5d-a085-6e4e6950909b', true);
SELECT current_user, count(*) AS visible_journals FROM journals;
\echo '--- Q1 neraca saldo 2025'
EXPLAIN (ANALYZE, BUFFERS) SELECT a.id, a.code, a.name, a.class,
 COALESCE(SUM(CASE WHEN j.journal_date < '2025-01-01' THEN ((l.debit - l.credit)*100)::bigint ELSE 0 END), 0)::bigint,
 COALESCE(SUM(CASE WHEN j.journal_date >= '2025-01-01' THEN (l.debit*100)::bigint ELSE 0 END), 0)::bigint,
 COALESCE(SUM(CASE WHEN j.journal_date >= '2025-01-01' THEN (l.credit*100)::bigint ELSE 0 END), 0)::bigint
 FROM gl_accounts a LEFT JOIN journal_lines l ON l.account_id = a.id
 LEFT JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= '2025-12-31'
 WHERE NOT a.is_group GROUP BY a.id ORDER BY a.code;
\echo '--- Q2 neraca per 2026-12-31'
EXPLAIN (ANALYZE, BUFFERS) SELECT a.id, a.code, a.name, a.class, COALESCE(SUM(((l.debit - l.credit)*100)::bigint), 0)::bigint
 FROM gl_accounts a JOIN journal_lines l ON l.account_id = a.id
 JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= '2026-12-31'
 WHERE NOT a.is_group AND a.class IN ('asset','liability','equity') GROUP BY a.id ORDER BY a.code;
\echo '--- Q3 laba rugi 2025'
EXPLAIN (ANALYZE, BUFFERS) SELECT a.id, a.code, a.name, a.class, COALESCE(SUM(((l.credit - l.debit)*100)::bigint), 0)::bigint
 FROM gl_accounts a JOIN journal_lines l ON l.account_id = a.id
 JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date BETWEEN '2025-01-01' AND '2025-12-31'
  AND j.kind <> 'closing' AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing')
 WHERE NOT a.is_group AND a.class IN ('revenue','cogs','expense','other_revenue','other_expense') GROUP BY a.id ORDER BY a.code;
\echo '--- Q4 buku besar akun 1101, 2025, halaman 1 (CTE saldo berjalan)'
EXPLAIN (ANALYZE, BUFFERS) WITH lines AS (
 SELECT j.journal_date, j.id AS journal_id, l.line_no, j.number, COALESCE(NULLIF(l.memo, ''), j.memo) AS memo,
  (l.debit*100)::bigint AS debit, (l.credit*100)::bigint AS credit,
  (0::bigint + SUM(((l.debit - l.credit)*100)::bigint) OVER (ORDER BY j.journal_date, j.id, l.line_no))::bigint AS balance
 FROM journal_lines l JOIN journals j ON j.id = l.journal_id
 WHERE l.account_id = (SELECT id FROM gl_accounts WHERE code = '1101') AND j.status = 'posted' AND j.journal_date BETWEEN '2025-01-01' AND '2025-12-31')
 SELECT journal_date, journal_id, line_no, number, memo, debit, credit, balance FROM lines ORDER BY journal_date, journal_id, line_no LIMIT 101;
\echo '--- Q5 daftar jurnal halaman 1 (posted)'
EXPLAIN (ANALYZE, BUFFERS) SELECT j.id, j.number, j.journal_date, j.memo, j.status,
 (COALESCE((SELECT sum(debit) FROM journal_lines WHERE journal_id = j.id),0)*100)::bigint, j.kind, j.reverses_id, (SELECT r.id FROM journals r WHERE r.reverses_id = j.id)
 FROM journals j WHERE j.status = 'posted' ORDER BY j.journal_date DESC, j.id DESC LIMIT 26;
\echo '--- Q6 saldo nominal untuk jurnal penutup 2025'
EXPLAIN (ANALYZE, BUFFERS) SELECT l.account_id, SUM(((l.credit - l.debit)*100)::bigint)::bigint
 FROM journal_lines l JOIN journals j ON j.id = l.journal_id JOIN gl_accounts a ON a.id = l.account_id
 WHERE j.status = 'posted' AND j.journal_date BETWEEN '2025-01-01' AND '2025-12-31' AND NOT a.is_group
 AND a.class IN ('revenue','cogs','expense','other_revenue','other_expense') AND j.kind <> 'closing'
 AND NOT EXISTS (SELECT 1 FROM journals c WHERE c.id = j.reverses_id AND c.kind = 'closing') GROUP BY l.account_id;
ROLLBACK;
