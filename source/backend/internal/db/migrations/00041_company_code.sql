-- +goose Up
-- Kode singkat perusahaan untuk tampilan. Yang sudah ada diisi inisial nama tanpa badan usaha (PT Nusantara Niaga Sejahtera -> NNS).
ALTER TABLE companies ADD COLUMN code text NOT NULL DEFAULT '';
UPDATE companies SET code = left(upper(regexp_replace(regexp_replace(name, '^\s*(PT|CV|UD|PD|Fa)\M\.?\s*(?=\w)', '', 'i'), '\W*(\w)\w*\W*', '\1', 'g')), 10);

-- +goose Down
ALTER TABLE companies DROP COLUMN code;
