-- +goose Up
-- Tutup periode bertahap: review 1..3 -> diajukan (submitted) -> disetujui (closed) + jurnal penutup bulanan.

ALTER TABLE accounting_periods DROP CONSTRAINT accounting_periods_status_check;
ALTER TABLE accounting_periods
  ADD CONSTRAINT accounting_periods_status_check CHECK (status IN ('open','submitted','closed')),
  ADD COLUMN review_step        smallint NOT NULL DEFAULT 0 CHECK (review_step BETWEEN 0 AND 3), -- 1 pendapatan, 2 pengeluaran, 3 kas/bank
  ADD COLUMN submitted_by       uuid REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN submitted_at       timestamptz,
  ADD COLUMN closed_by          uuid REFERENCES accounts(id) ON DELETE SET NULL,
  ADD COLUMN closed_at          timestamptz,
  ADD COLUMN closing_journal_id uuid REFERENCES journals(id) ON DELETE SET NULL; -- laba bersih -> laba ditahan; NULL bila labanya nol
CREATE INDEX accounting_periods_closing_journal_id_fk ON accounting_periods (closing_journal_id);

-- Jurnal penyesuaian: kolom tersendiri di neraca lajur.
ALTER TABLE journals DROP CONSTRAINT journals_kind_check;
ALTER TABLE journals ADD CONSTRAINT journals_kind_check CHECK (kind IN ('general','opening','reversal','closing','adjustment'));

-- +goose Down
UPDATE journals SET kind = 'general' WHERE kind = 'adjustment';
ALTER TABLE journals DROP CONSTRAINT journals_kind_check;
ALTER TABLE journals ADD CONSTRAINT journals_kind_check CHECK (kind IN ('general','opening','reversal','closing'));
UPDATE accounting_periods SET status = 'open' WHERE status = 'submitted';
ALTER TABLE accounting_periods DROP COLUMN closing_journal_id, DROP COLUMN closed_at, DROP COLUMN closed_by, DROP COLUMN submitted_at,
  DROP COLUMN submitted_by, DROP COLUMN review_step, DROP CONSTRAINT accounting_periods_status_check;
ALTER TABLE accounting_periods ADD CONSTRAINT accounting_periods_status_check CHECK (status IN ('open','closed'));
