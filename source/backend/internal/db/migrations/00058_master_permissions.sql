-- +goose Up
-- Barang, satuan, kategori, dan gudang kini dijaga izin submenunya sendiri (company.items, company.warehouses), bukan izin
-- pengaturan mana pun. Peran yang selama ini bisa mengubahnya tetap bisa.
INSERT INTO role_permissions (role_id, company_id, module, action)
SELECT DISTINCT p.role_id, p.company_id, m.module, p.action
FROM role_permissions p CROSS JOIN (VALUES ('company.items'), ('company.warehouses')) m(module)
WHERE (p.module = 'settings' OR p.module LIKE 'settings.%') AND p.action IN ('create','edit','delete')
ON CONFLICT DO NOTHING;

-- +goose Down
-- Tidak dibalik: baris tambahan tidak bisa dibedakan dari pilihan pengguna, dan versi lama mengabaikannya.
SELECT 1;
