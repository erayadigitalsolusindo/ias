-- +goose Up
-- PIN kunci layar (Ctrl+Alt+L): 6 digit, disimpan sebagai hash argon2id seperti kata sandi. NULL = belum dibuat.
ALTER TABLE accounts ADD COLUMN pin_hash text;

-- +goose Down
ALTER TABLE accounts DROP COLUMN pin_hash;
