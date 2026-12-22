-- +goose Up
-- Refresh token yang baru saja diganti masih diterima sebentar: tab dan jendela (iframe) memperbarui sesi bersamaan dengan cookie yang sama.
ALTER TABLE auth_sessions
  ADD COLUMN prev_refresh_hash text,
  ADD COLUMN rotated_at timestamptz;
CREATE INDEX ON auth_sessions (prev_refresh_hash);

-- +goose Down
ALTER TABLE auth_sessions DROP COLUMN rotated_at, DROP COLUMN prev_refresh_hash;
