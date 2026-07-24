package store

import (
	"context"
	"time"

	"github.com/nulllvoid/help/internal/models"
)

// GetOrCreateUserByPhoneHash looks up a user by their hashed phone number,
// creating a new record on first contact. Raw phone numbers never reach
// this layer — callers must hash (for lookup) and encrypt (for later
// messaging) them first; see internal/hashutil.
func (s *Store) GetOrCreateUserByPhoneHash(ctx context.Context, phoneHash, phoneEncrypted string) (models.User, error) {
	var u models.User
	err := s.Pool.QueryRow(ctx,
		`SELECT id, phone_hash, phone_encrypted, created_at, COALESCE(last_order_time, 'epoch'), is_blocked
		 FROM users WHERE phone_hash = $1`, phoneHash,
	).Scan(&u.ID, &u.PhoneHash, &u.PhoneEncrypted, &u.CreatedAt, &u.LastOrderTime, &u.IsBlocked)
	if err == nil {
		return u, nil
	}

	err = s.Pool.QueryRow(ctx,
		`INSERT INTO users (phone_hash, phone_encrypted) VALUES ($1, $2)
		 RETURNING id, phone_hash, phone_encrypted, created_at, COALESCE(last_order_time, 'epoch'), is_blocked`,
		phoneHash, phoneEncrypted,
	).Scan(&u.ID, &u.PhoneHash, &u.PhoneEncrypted, &u.CreatedAt, &u.LastOrderTime, &u.IsBlocked)
	return u, err
}

// PhoneEncryptedByUserID returns the encrypted phone number for a user, for
// callers (e.g. the dispatch broadcast) that only have a batch's user_ids
// and need to recover a contactable WhatsApp number.
func (s *Store) PhoneEncryptedByUserID(ctx context.Context, userID string) (string, error) {
	var enc string
	err := s.Pool.QueryRow(ctx, `SELECT phone_encrypted FROM users WHERE id = $1`, userID).Scan(&enc)
	return enc, err
}

func (s *Store) TouchLastOrderTime(ctx context.Context, userID string, t time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE users SET last_order_time = $1 WHERE id = $2`, t, userID)
	return err
}
