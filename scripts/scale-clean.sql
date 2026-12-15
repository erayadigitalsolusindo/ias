-- Hapus data uji skala (perusahaan + organisasi bernama SCALE-TEST).
\set ON_ERROR_STOP on
DELETE FROM journal_lines WHERE company_id IN (SELECT id FROM companies WHERE name = 'SCALE-TEST');
DELETE FROM journals WHERE company_id IN (SELECT id FROM companies WHERE name = 'SCALE-TEST');
DELETE FROM organizations WHERE name = 'SCALE-TEST';
