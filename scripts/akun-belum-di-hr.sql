-- Hanya membaca. Akun IAS yang belum siap untuk SSO_PROVIDER=hr. Cara pakai: docs/PERALIHAN-LOGIN-HR.md langkah 2.
-- Variabel psql "hr" = keluaran eraya_hr/scripts/akun-untuk-ias.sql (baris "email|status"). Butuh migrasi 00060.
SET default_transaction_read_only = on;
WITH hr AS (
  SELECT split_part(x, '|', 1) AS email, split_part(x, '|', 2) AS status FROM regexp_split_to_table(:'hr', '\r?\n') x
), ias AS (
  SELECT a.email, a.name, keeps_local_password(a.id) AS darurat, a.password_hash IS NOT NULL AS punya_sandi, coalesce(hr.status, 'tidak ada di HR') AS status_hr
  FROM accounts a LEFT JOIN hr ON hr.email = lower(a.email) WHERE a.status = 'active'
)
SELECT email, name AS nama, status_hr,
  CASE WHEN NOT darurat THEN 'anggota' WHEN punya_sandi THEN 'pemilik/pengelola' ELSE 'pemilik/pengelola TANPA sandi lokal' END AS jenis
FROM ias WHERE status_hr <> 'siap' OR (darurat AND NOT punya_sandi) ORDER BY darurat DESC, email;
