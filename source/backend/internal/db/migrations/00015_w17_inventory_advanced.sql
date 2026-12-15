-- +goose Up
-- Persediaan lanjutan: FIFO, stok minus (opsi), batch/seri/kedaluwarsa, konversi satuan, BOM, konsinyasi & penerimaan dari pemilik.

CREATE TABLE inventory_settings (
  company_id         uuid PRIMARY KEY REFERENCES companies(id) ON DELETE CASCADE,
  valuation          text NOT NULL DEFAULT 'average' CHECK (valuation IN ('average','fifo')),
  allow_negative     boolean NOT NULL DEFAULT false,
  consign_account_id uuid REFERENCES gl_accounts(id),         -- hutang konsinyasi
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CHECK (NOT allow_negative OR valuation = 'average')
);

ALTER TABLE items ADD COLUMN tracking text NOT NULL DEFAULT 'none' CHECK (tracking IN ('none','batch','serial')),
  ADD CONSTRAINT items_tracking_stock CHECK (tracking = 'none' OR track_stock);

CREATE TABLE item_units (
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  item_id    uuid NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  unit_id    uuid NOT NULL REFERENCES units(id),
  factor     numeric(18,6) NOT NULL CHECK (factor > 0),       -- 1 satuan ini = factor × satuan dasar barang
  PRIMARY KEY (item_id, unit_id)
);
CREATE TABLE item_bom (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  parent_id    uuid NOT NULL REFERENCES items(id) ON DELETE CASCADE,
  component_id uuid NOT NULL REFERENCES items(id),
  qty          numeric(18,4) NOT NULL CHECK (qty > 0),         -- per 1 satuan dasar induk
  PRIMARY KEY (parent_id, component_id),
  CHECK (parent_id <> component_id)
);

-- Saldo per (barang, gudang, pemilik konsinyasi); NULL = stok milik sendiri. Syarat qty/nilai ≥ 0 kini dijaga service (stok minus opsional).
-- +goose StatementBegin
DO $$ DECLARE r record; BEGIN
  FOR r IN SELECT conname FROM pg_constraint WHERE conrelid = 'stock_balances'::regclass AND contype = 'c' LOOP
    EXECUTE format('ALTER TABLE stock_balances DROP CONSTRAINT %I', r.conname);
  END LOOP;
  FOR r IN SELECT conname FROM pg_constraint WHERE conrelid = 'stock_moves'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%transfer_in%' LOOP
    EXECUTE format('ALTER TABLE stock_moves DROP CONSTRAINT %I', r.conname);
  END LOOP;
  FOR r IN SELECT conname FROM pg_constraint WHERE conrelid = 'stock_docs'::regclass AND contype = 'c' AND pg_get_constraintdef(oid) LIKE '%opname%' LOOP
    EXECUTE format('ALTER TABLE stock_docs DROP CONSTRAINT %I', r.conname);
  END LOOP;
END $$;
-- +goose StatementEnd
ALTER TABLE stock_balances DROP CONSTRAINT stock_balances_pkey;
ALTER TABLE stock_balances ADD COLUMN consignor_id uuid REFERENCES partners(id),
  ADD COLUMN owner_key uuid GENERATED ALWAYS AS (COALESCE(consignor_id, '00000000-0000-0000-0000-000000000000'::uuid)) STORED;
ALTER TABLE stock_balances ADD PRIMARY KEY (item_id, warehouse_id, owner_key);

ALTER TABLE stock_moves ADD COLUMN consignor_id uuid REFERENCES partners(id),
  ADD COLUMN batch_no text NOT NULL DEFAULT '',
  ADD COLUMN expiry date,
  ADD COLUMN amount_ref numeric(18,2),                         -- penjualan konsinyasi: pendapatan baris (untuk komisi)
  ADD CONSTRAINT stock_moves_kind_check CHECK (kind IN ('purchase','purchase_return','sale','sale_return','adjustment','opname','transfer_in','transfer_out',
    'assembly_in','assembly_out','consign_in','consign_out','receipt'));
CREATE INDEX ON stock_moves (company_id, consignor_id) WHERE consignor_id IS NOT NULL;

ALTER TABLE stock_docs ADD COLUMN partner_id uuid REFERENCES partners(id), ADD COLUMN treatment text,
  ADD CONSTRAINT stock_docs_kind_check CHECK (kind IN ('adjustment','opname','transfer','assembly','consign_in','consign_return','owner_receipt'));

CREATE TABLE stock_layers (   -- lapisan FIFO (hanya bila valuation = fifo)
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  seq          bigserial NOT NULL,
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  item_id      uuid NOT NULL REFERENCES items(id),
  warehouse_id uuid NOT NULL REFERENCES warehouses(id),
  consignor_id uuid REFERENCES partners(id),
  qty          numeric(18,4) NOT NULL CHECK (qty > 0),
  value        numeric(18,2) NOT NULL
);
CREATE INDEX ON stock_layers (item_id, warehouse_id, seq);

CREATE TABLE stock_batches (
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  item_id      uuid NOT NULL REFERENCES items(id),
  warehouse_id uuid NOT NULL REFERENCES warehouses(id),
  batch_no     text NOT NULL CHECK (batch_no <> ''),
  expiry       date,
  qty          numeric(18,4) NOT NULL DEFAULT 0 CHECK (qty >= 0),
  PRIMARY KEY (item_id, warehouse_id, batch_no)
);

-- Setoran ke pemilik barang konsinyasi: Dr hutang konsinyasi / Cr kas-bank.
CREATE TABLE consign_settlements (
  id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id      uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  number          text NOT NULL,
  partner_id      uuid NOT NULL REFERENCES partners(id),
  pay_date        date NOT NULL,
  cash_account_id uuid NOT NULL REFERENCES gl_accounts(id),
  amount          numeric(18,2) NOT NULL CHECK (amount > 0),
  memo            text NOT NULL DEFAULT '',
  journal_id      uuid NOT NULL REFERENCES journals(id),
  created_by      uuid REFERENCES accounts(id) ON DELETE SET NULL,
  created_at      timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);

-- +goose StatementBegin
DO $$ DECLARE t text; BEGIN
  FOREACH t IN ARRAY ARRAY['inventory_settings','item_units','item_bom','stock_layers','stock_batches','consign_settlements'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY', t);
    EXECUTE format($p$CREATE POLICY tenant ON %I USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
      WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)$p$, t);
  END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
DROP TABLE consign_settlements, stock_batches, stock_layers, item_bom, item_units, inventory_settings;
