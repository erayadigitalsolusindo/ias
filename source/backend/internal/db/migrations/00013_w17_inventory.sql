-- +goose Up
-- W17–18: persediaan. Stok = ledger pergerakan (stock_moves, append-only); stock_balances = saldo turunan (dikunci per barang+gudang).
-- Nilai dengan rata-rata bergerak, urut menurut waktu pencatatan (seq), bukan tanggal dokumen.

CREATE TABLE warehouses (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  code       text NOT NULL CHECK (code <> ''),
  name       text NOT NULL CHECK (name <> ''),
  manager    text NOT NULL DEFAULT '',          -- pengelola (penguasaan fisik, FR-IN-12)
  active     boolean NOT NULL DEFAULT true,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, code)
);

ALTER TABLE items
  ADD COLUMN track_stock          boolean NOT NULL DEFAULT false,
  ADD COLUMN inventory_account_id uuid REFERENCES gl_accounts(id),
  ADD COLUMN cogs_account_id      uuid REFERENCES gl_accounts(id),
  ADD COLUMN min_stock            numeric(18,4) NOT NULL DEFAULT 0 CHECK (min_stock >= 0),
  ADD CONSTRAINT items_stock_accounts CHECK (NOT track_stock OR (kind = 'goods' AND inventory_account_id IS NOT NULL AND cogs_account_id IS NOT NULL));

-- Dokumen stok manual: penyesuaian, opname, transfer. Jurnal hanya bila ada selisih nilai (transfer antar gudang tanpa jurnal, FR-IN-14).
CREATE TABLE stock_docs (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  kind            text NOT NULL CHECK (kind IN ('adjustment','opname','transfer')),
  number          text NOT NULL,
  doc_date        date NOT NULL,
  warehouse_id    uuid NOT NULL REFERENCES warehouses(id),
  to_warehouse_id uuid REFERENCES warehouses(id),
  memo            text NOT NULL DEFAULT '',
  journal_id      uuid REFERENCES journals(id),
  created_by      uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number),
  CHECK ((kind = 'transfer') = (to_warehouse_id IS NOT NULL))
);
CREATE TABLE stock_doc_lines (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  doc_id     uuid NOT NULL REFERENCES stock_docs(id) ON DELETE CASCADE,
  item_id    uuid NOT NULL REFERENCES items(id),
  qty        numeric(18,4) NOT NULL,             -- adjustment/transfer: jumlah (adjustment bertanda); opname: hasil hitung
  system_qty numeric(18,4),                      -- opname: saldo sistem saat disimpan
  unit_cost  numeric(18,4),                      -- penyesuaian masuk: biaya per unit (bila kosong = rata-rata)
  value      numeric(18,2) NOT NULL DEFAULT 0    -- nilai pergerakan (selisih), tanda mengikuti qty
);
CREATE INDEX ON stock_doc_lines (doc_id);

CREATE TABLE stock_balances (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  item_id      uuid NOT NULL REFERENCES items(id),
  warehouse_id uuid NOT NULL REFERENCES warehouses(id),
  qty          numeric(18,4) NOT NULL DEFAULT 0 CHECK (qty >= 0),
  value        numeric(18,2) NOT NULL DEFAULT 0 CHECK (value >= 0 AND (qty > 0 OR value = 0)),
  PRIMARY KEY (item_id, warehouse_id)
);
CREATE INDEX ON stock_balances (company_id);

-- Ledger stok: hanya INSERT/SELECT. Dimensi kepemilikan (FR-IN-12): fisik = gudang (+pengelola); tiga lainnya mitra (NULL = perusahaan sendiri).
CREATE TABLE stock_moves (
  id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  seq                bigserial NOT NULL,
  company_id         uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  item_id            uuid NOT NULL REFERENCES items(id),
  warehouse_id       uuid NOT NULL REFERENCES warehouses(id),
  move_date          date NOT NULL,
  kind               text NOT NULL CHECK (kind IN ('purchase','purchase_return','sale','sale_return','adjustment','opname','transfer_in','transfer_out')),
  qty                numeric(18,4) NOT NULL CHECK (qty <> 0),
  value              numeric(18,2) NOT NULL,     -- bertanda sama dengan qty
  source_type        text NOT NULL,
  source_id          uuid NOT NULL,
  legal_owner_id     uuid REFERENCES partners(id),
  financial_party_id uuid REFERENCES partners(id),
  beneficiary_id     uuid REFERENCES partners(id),
  memo               text NOT NULL DEFAULT '',
  created_by         uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at         timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ON stock_moves (company_id, item_id, warehouse_id, seq);
CREATE INDEX ON stock_moves (source_id);

-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['warehouses','stock_docs','stock_doc_lines','stock_balances','stock_moves'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format($p$CREATE POLICY tenant ON %I USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
      WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)$p$, t);
  END LOOP;
END $$;
-- +goose StatementEnd
REVOKE UPDATE, DELETE, TRUNCATE ON stock_moves FROM siak_app;

-- +goose Down
DROP TABLE stock_moves, stock_balances, stock_doc_lines, stock_docs, warehouses;
ALTER TABLE items DROP CONSTRAINT items_stock_accounts, DROP COLUMN track_stock, DROP COLUMN inventory_account_id, DROP COLUMN cogs_account_id, DROP COLUMN min_stock;
