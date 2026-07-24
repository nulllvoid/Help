package store

import (
	"context"

	"github.com/nulllvoid/help/internal/models"
)

func (s *Store) ActiveRestaurants(ctx context.Context) ([]models.Restaurant, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id, name, active FROM restaurants WHERE active = true ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Restaurant
	for rows.Next() {
		var r models.Restaurant
		if err := rows.Scan(&r.ID, &r.Name, &r.Active); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) MenuItemsByRestaurant(ctx context.Context, restaurantID string) ([]models.MenuItem, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, restaurant_id, name, price_inr FROM menu_items WHERE restaurant_id = $1 ORDER BY name`,
		restaurantID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.MenuItem
	for rows.Next() {
		var m models.MenuItem
		if err := rows.Scan(&m.ID, &m.RestaurantID, &m.Name, &m.PriceINR); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) MenuItem(ctx context.Context, id string) (models.MenuItem, error) {
	var m models.MenuItem
	err := s.Pool.QueryRow(ctx,
		`SELECT id, restaurant_id, name, price_inr FROM menu_items WHERE id = $1`, id,
	).Scan(&m.ID, &m.RestaurantID, &m.Name, &m.PriceINR)
	return m, err
}
