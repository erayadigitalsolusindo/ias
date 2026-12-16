-- +goose Up
-- Header Idempotency-Key: baris dibuat di transaksi yang sama dengan dokumennya, jadi kunci dan dokumen selalu ada atau tidak ada bersama.
-- status NULL = dokumen tersimpan tetapi balasannya belum tercatat.
CREATE TABLE idempotency_keys (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  account_id   uuid NOT NULL,
  key          text NOT NULL,
  request_hash bytea NOT NULL,
  status       int,
  response     bytea,
  created_at   timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (company_id, account_id, key)
);
CREATE INDEX idempotency_keys_age_idx ON idempotency_keys (company_id, created_at);
ALTER TABLE idempotency_keys ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON idempotency_keys USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE idempotency_keys;
