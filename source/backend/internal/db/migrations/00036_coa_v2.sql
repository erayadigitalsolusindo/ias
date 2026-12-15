-- +goose Up
-- COA v2: 5 kelas tetap (asset, liability, equity, revenue, expense). HPP, pendapatan lain,
-- beban lain dibedakan lewat pl_section, bukan kelas. Lihat workspace/prd/ROADMAP-COA-V2.md.

ALTER TABLE gl_accounts DROP CONSTRAINT gl_accounts_class_check;
ALTER TABLE group_accounts DROP CONSTRAINT group_accounts_class_check;

ALTER TABLE gl_accounts
  ADD COLUMN pl_section text CHECK (pl_section IN ('revenue','other_revenue','cogs','opex','other_expense')),
  ADD COLUMN is_contra  boolean NOT NULL DEFAULT false,
  ADD COLUMN must_have  boolean NOT NULL DEFAULT false,
  ADD COLUMN locked     boolean NOT NULL DEFAULT false,
  ADD COLUMN sys_key    text CHECK (sys_key <> ''),
  ADD COLUMN subledger  text NOT NULL DEFAULT 'none' CHECK (subledger IN ('none','contact','item','fixed_asset','bank','prepaid')),
  ADD COLUMN depr_method text CHECK (depr_method IN ('straight_line','double_declining','sum_of_years'));
ALTER TABLE group_accounts ADD COLUMN pl_section text CHECK (pl_section IN ('revenue','other_revenue','cogs','opex','other_expense'));

-- Peta kelas lama -> (kelas baru, pl_section)
UPDATE gl_accounts SET pl_section = CASE class
    WHEN 'revenue' THEN 'revenue' WHEN 'other_revenue' THEN 'other_revenue'
    WHEN 'cogs' THEN 'cogs' WHEN 'expense' THEN 'opex' WHEN 'other_expense' THEN 'other_expense' END
  WHERE class IN ('revenue','other_revenue','cogs','expense','other_expense');
UPDATE group_accounts SET pl_section = CASE class
    WHEN 'revenue' THEN 'revenue' WHEN 'other_revenue' THEN 'other_revenue'
    WHEN 'cogs' THEN 'cogs' WHEN 'expense' THEN 'opex' WHEN 'other_expense' THEN 'other_expense' END
  WHERE class IN ('revenue','other_revenue','cogs','expense','other_expense');
UPDATE gl_accounts SET class = CASE WHEN class = 'other_revenue' THEN 'revenue' WHEN class IN ('cogs','other_expense') THEN 'expense' ELSE class END;
UPDATE group_accounts SET class = CASE WHEN class = 'other_revenue' THEN 'revenue' WHEN class IN ('cogs','other_expense') THEN 'expense' ELSE class END;

ALTER TABLE gl_accounts
  ADD CONSTRAINT gl_accounts_class_check CHECK (class IN ('asset','liability','equity','revenue','expense')),
  ADD CONSTRAINT gl_accounts_pl_section_class CHECK (
    (class IN ('revenue','expense')) = (pl_section IS NOT NULL)
    AND (pl_section IS NULL OR (class = 'revenue') = (pl_section IN ('revenue','other_revenue')))),
  ADD CONSTRAINT gl_accounts_group_no_subledger CHECK (NOT is_group OR subledger = 'none'),
  ADD CONSTRAINT gl_accounts_depr_asset CHECK (depr_method IS NULL OR subledger = 'fixed_asset');
ALTER TABLE group_accounts
  ADD CONSTRAINT group_accounts_class_check CHECK (class IN ('asset','liability','equity','revenue','expense')),
  ADD CONSTRAINT group_accounts_pl_section_class CHECK (
    (class IN ('revenue','expense')) = (pl_section IS NOT NULL)
    AND (pl_section IS NULL OR (class = 'revenue') = (pl_section IN ('revenue','other_revenue'))));

CREATE UNIQUE INDEX gl_accounts_sys_key ON gl_accounts (company_id, sys_key) WHERE sys_key IS NOT NULL;

-- +goose Down
DROP INDEX gl_accounts_sys_key;
ALTER TABLE gl_accounts DROP CONSTRAINT gl_accounts_class_check, DROP CONSTRAINT gl_accounts_pl_section_class,
  DROP CONSTRAINT gl_accounts_group_no_subledger, DROP CONSTRAINT gl_accounts_depr_asset;
ALTER TABLE group_accounts DROP CONSTRAINT group_accounts_class_check, DROP CONSTRAINT group_accounts_pl_section_class;
UPDATE gl_accounts SET class = CASE pl_section WHEN 'other_revenue' THEN 'other_revenue' WHEN 'cogs' THEN 'cogs'
  WHEN 'other_expense' THEN 'other_expense' ELSE class END WHERE pl_section IS NOT NULL;
UPDATE group_accounts SET class = CASE pl_section WHEN 'other_revenue' THEN 'other_revenue' WHEN 'cogs' THEN 'cogs'
  WHEN 'other_expense' THEN 'other_expense' ELSE class END WHERE pl_section IS NOT NULL;
ALTER TABLE gl_accounts DROP COLUMN pl_section, DROP COLUMN is_contra, DROP COLUMN must_have, DROP COLUMN locked,
  DROP COLUMN sys_key, DROP COLUMN subledger, DROP COLUMN depr_method;
ALTER TABLE group_accounts DROP COLUMN pl_section;
ALTER TABLE gl_accounts ADD CONSTRAINT gl_accounts_class_check CHECK (class IN ('asset','liability','equity','revenue','cogs','expense','other_revenue','other_expense'));
ALTER TABLE group_accounts ADD CONSTRAINT group_accounts_class_check CHECK (class IN ('asset','liability','equity','revenue','cogs','expense','other_revenue','other_expense'));
