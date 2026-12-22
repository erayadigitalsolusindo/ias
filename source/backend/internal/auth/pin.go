package auth

import (
	"context"
	"errors"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

var (
	ErrPINInvalid = errors.New("pin_invalid")
	ErrPINNotSet  = errors.New("pin_not_set")
	pinRe         = regexp.MustCompile(`^\d{6}$`)
)

// SetPIN membuat atau mengganti PIN kunci layar. Mengganti wajib menyertakan PIN lama.
func (s *Service) SetPIN(ctx context.Context, acct uuid.UUID, oldPIN, newPIN string) error {
	if !pinRe.MatchString(newPIN) {
		return ErrInvalidInput
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var h *string
		if err := tx.QueryRow(ctx, `SELECT pin_hash FROM accounts WHERE id = $1 FOR UPDATE`, acct).Scan(&h); err != nil {
			return err
		}
		if h != nil && !checkPassword(oldPIN, *h) {
			return ErrPINInvalid
		}
		_, err := tx.Exec(ctx, `UPDATE accounts SET pin_hash = $2 WHERE id = $1`, acct, hashPassword(newPIN))
		return err
	})
}

// VerifyPIN membuka kunci layar.
func (s *Service) VerifyPIN(ctx context.Context, acct uuid.UUID, pin string) error {
	var h *string
	if err := s.pool.QueryRow(ctx, `SELECT pin_hash FROM accounts WHERE id = $1`, acct).Scan(&h); err != nil {
		return err
	}
	if h == nil {
		return ErrPINNotSet
	}
	if !checkPassword(pin, *h) {
		return ErrPINInvalid
	}
	return nil
}

// SetIdle mengatur lama tanpa aktivitas (5-480 menit) sebelum sesi habis dan yang terjadi sesudahnya: "lock" atau "logout".
func (s *Service) SetIdle(ctx context.Context, acct uuid.UUID, action string, minutes int) error {
	if (action != "lock" && action != "logout") || minutes < 5 || minutes > 480 {
		return ErrInvalidInput
	}
	_, err := s.pool.Exec(ctx, `UPDATE accounts SET idle_action = $2, idle_minutes = $3 WHERE id = $1`, acct, action, minutes)
	return err
}
