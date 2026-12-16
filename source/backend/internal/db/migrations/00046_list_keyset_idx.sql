-- +goose Up
-- Indeks urutan daftar dokumen (tanggal, nomor, id) supaya halaman berkursor tidak menyortir seluruh tabel.
CREATE INDEX sales_quotes_list_idx ON sales_quotes (company_id, quote_date DESC, number DESC, id DESC);
CREATE INDEX sales_invoices_list_idx ON sales_invoices (company_id, doc_date DESC, number DESC, id DESC);
CREATE INDEX sales_receipts_list_idx ON sales_receipts (company_id, receipt_date DESC, number DESC, id DESC);
CREATE INDEX purchase_orders_list_idx ON purchase_orders (company_id, order_date DESC, number DESC, id DESC);
CREATE INDEX purchase_bills_list_idx ON purchase_bills (company_id, doc_date DESC, number DESC, id DESC);
CREATE INDEX purchase_payments_list_idx ON purchase_payments (company_id, pay_date DESC, number DESC, id DESC);
CREATE INDEX purchase_expenses_list_idx ON purchase_expenses (company_id, exp_date DESC, number DESC, id DESC);
CREATE INDEX stock_docs_list_idx ON stock_docs (company_id, doc_date DESC, number DESC, id DESC);

-- +goose Down
DROP INDEX sales_quotes_list_idx, sales_invoices_list_idx, sales_receipts_list_idx, purchase_orders_list_idx,
  purchase_bills_list_idx, purchase_payments_list_idx, purchase_expenses_list_idx, stock_docs_list_idx;
