BEGIN;
SELECT set_config('app.company_id', 'b30dd6ac-e20b-4c5d-a085-6e4e6950909b', true);
EXPLAIN (ANALYZE) SELECT a.id, a.code, a.name, a.class,
 COALESCE(SUM(CASE WHEN x.journal_date < '2025-01-01' THEN ((x.debit - x.credit)*100)::bigint ELSE 0 END), 0)::bigint,
 COALESCE(SUM(CASE WHEN x.journal_date >= '2025-01-01' THEN (x.debit*100)::bigint ELSE 0 END), 0)::bigint,
 COALESCE(SUM(CASE WHEN x.journal_date >= '2025-01-01' THEN (x.credit*100)::bigint ELSE 0 END), 0)::bigint
 FROM gl_accounts a LEFT JOIN (SELECT l.account_id, j.journal_date, l.debit, l.credit FROM journal_lines l
   JOIN journals j ON j.id = l.journal_id AND j.status = 'posted' AND j.journal_date <= '2025-12-31') x ON x.account_id = a.id
 WHERE NOT a.is_group GROUP BY a.id ORDER BY a.code;
ROLLBACK;
