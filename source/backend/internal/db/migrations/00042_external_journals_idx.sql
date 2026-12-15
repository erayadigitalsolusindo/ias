-- +goose Up
-- Dicari per jurnal saat menghapus draf API dan saat mengisi source/ref pada peristiwa webhook.
CREATE INDEX external_journals_journal_idx ON external_journals (journal_id);

-- +goose Down
DROP INDEX external_journals_journal_idx;
