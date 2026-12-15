-- +goose Up
-- W24: bukti potong (BPPU/BPNR), setoran pajak (kode billing + NTPN), bukti potong masuk.
-- Slip dibuat dari pembayaran hutang yang sudah memotong PPh (W20); jurnal tidak berubah.

CREATE TABLE tax_withholding_slips (
  id                  uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id          uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  purchase_payment_id uuid NOT NULL REFERENCES purchase_payments(id),
  number              text NOT NULL,
  kind                text NOT NULL DEFAULT 'bppu' CHECK (kind IN ('bppu','bpnr')),
  partner_id          uuid NOT NULL REFERENCES partners(id),
  partner_name        text NOT NULL,
  partner_npwp        text,
  doc_date            date NOT NULL,
  period              text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  pph_code            text NOT NULL,
  pph_rate            numeric(10,4) NOT NULL CHECK (pph_rate > 0),
  dpp                 numeric(18,2) NOT NULL CHECK (dpp > 0),
  pph_amount          numeric(18,2) NOT NULL CHECK (pph_amount > 0),
  note                text,
  created_by          uuid REFERENCES accounts(id),
  created_at          timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, purchase_payment_id),
  UNIQUE (company_id, number)
);
CREATE INDEX ON tax_withholding_slips (company_id, period);

CREATE TABLE tax_deposits (
  id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id   uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  tax_kind     text NOT NULL CHECK (tax_kind IN ('ppn','pph23','pph4_2','pph_final','other')),
  period       text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  amount       numeric(18,2) NOT NULL CHECK (amount > 0),
  billing_code text NOT NULL CHECK (billing_code ~ '^[0-9]{15}$'),
  ntpn         text NOT NULL CHECK (ntpn ~ '^[0-9A-Z]{16}$'),
  paid_date    date NOT NULL,
  note         text,
  created_by   uuid REFERENCES accounts(id),
  created_at   timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, ntpn)
);
CREATE INDEX ON tax_deposits (company_id, period);

CREATE TABLE tax_withholding_in (
  id         uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  company_id uuid NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
  partner_id uuid REFERENCES partners(id),
  number     text NOT NULL,                                       -- nomor bukti potong dari pemotong
  kind       text NOT NULL DEFAULT 'bppu' CHECK (kind IN ('bppu','bpnr')),
  doc_date   date NOT NULL,
  period     text NOT NULL CHECK (period ~ '^[0-9]{4}-(0[1-9]|1[0-2])$'),
  dpp        numeric(18,2) NOT NULL CHECK (dpp > 0),
  pph_amount numeric(18,2) NOT NULL CHECK (pph_amount > 0),
  pph_code   text,
  note       text,
  created_by uuid REFERENCES accounts(id),
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (company_id, number)
);
CREATE INDEX ON tax_withholding_in (company_id, period);

ALTER TABLE tax_withholding_slips ENABLE ROW LEVEL SECURITY;
ALTER TABLE tax_deposits ENABLE ROW LEVEL SECURITY;
ALTER TABLE tax_withholding_in ENABLE ROW LEVEL SECURITY;
CREATE POLICY tenant ON tax_withholding_slips USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON tax_deposits USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);
CREATE POLICY tenant ON tax_withholding_in USING (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid)
  WITH CHECK (company_id = NULLIF(current_setting('app.company_id', true), '')::uuid);

-- +goose Down
DROP TABLE tax_withholding_in, tax_deposits, tax_withholding_slips;
