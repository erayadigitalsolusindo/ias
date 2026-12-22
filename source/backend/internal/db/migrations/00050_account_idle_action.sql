-- +goose Up
-- Sesi habis karena tidak ada aktivitas, diatur tiap akun di Profil: lamanya, dan yang terjadi sesudahnya (kunci layar lalu lanjut dengan PIN, atau langsung keluar).
ALTER TABLE accounts
  ADD COLUMN idle_action  text NOT NULL DEFAULT 'lock' CHECK (idle_action IN ('lock', 'logout')),
  ADD COLUMN idle_minutes int NOT NULL DEFAULT 15 CHECK (idle_minutes BETWEEN 5 AND 480);

-- +goose Down
ALTER TABLE accounts DROP COLUMN idle_minutes, DROP COLUMN idle_action;
