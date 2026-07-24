package store

import (
	"context"

	"github.com/nulllvoid/help/internal/models"
)

func (s *Store) CreateAdmin(ctx context.Context, username, passwordHash string) (models.Admin, error) {
	var a models.Admin
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO admins (username, password_hash) VALUES ($1, $2)
		 RETURNING id, username, password_hash, created_at`,
		username, passwordHash,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt)
	return a, err
}

func (s *Store) GetAdminByUsername(ctx context.Context, username string) (models.Admin, error) {
	var a models.Admin
	err := s.Pool.QueryRow(ctx,
		`SELECT id, username, password_hash, created_at FROM admins WHERE username = $1`, username,
	).Scan(&a.ID, &a.Username, &a.PasswordHash, &a.CreatedAt)
	return a, err
}
