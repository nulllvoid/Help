package store

import (
	"context"

	"github.com/nulllvoid/help/internal/models"
)

func (s *Store) CreateOrder(ctx context.Context, userID, restaurantID, itemDetails string, priceINR int) (models.Order, error) {
	var o models.Order
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO orders (user_id, restaurant_id, item_details, price_inr, status)
		 VALUES ($1, $2, $3, $4, 'pending')
		 RETURNING id, user_id, restaurant_id, item_details, price_inr, status, batch_id, created_at`,
		userID, restaurantID, itemDetails, priceINR,
	).Scan(&o.ID, &o.UserID, &o.RestaurantID, &o.ItemDetails, &o.PriceINR, &o.Status, &o.BatchID, &o.CreatedAt)
	return o, err
}

// PendingByRestaurant returns unbatched pending orders for a restaurant,
// oldest first, capped at limit. Used by the aggregator worker.
func (s *Store) PendingByRestaurant(ctx context.Context, restaurantID string, limit int) ([]models.Order, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, user_id, restaurant_id, item_details, price_inr, status, batch_id, created_at
		 FROM orders
		 WHERE restaurant_id = $1 AND status = 'pending' AND batch_id IS NULL
		 ORDER BY created_at ASC
		 LIMIT $2`, restaurantID, limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Order
	for rows.Next() {
		var o models.Order
		if err := rows.Scan(&o.ID, &o.UserID, &o.RestaurantID, &o.ItemDetails, &o.PriceINR, &o.Status, &o.BatchID, &o.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

// DistinctPendingRestaurants returns restaurant IDs that currently have at
// least one unbatched pending order.
func (s *Store) DistinctPendingRestaurants(ctx context.Context) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT DISTINCT restaurant_id FROM orders WHERE status = 'pending' AND batch_id IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) AssignOrdersToBatch(ctx context.Context, orderIDs []string, batchID string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE orders SET batch_id = $1 WHERE id = ANY($2)`, batchID, orderIDs)
	return err
}

// UsersForBatch returns the distinct user IDs with orders in a batch, used
// to broadcast dispatch notifications.
func (s *Store) UsersForBatch(ctx context.Context, batchID string) ([]string, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT DISTINCT user_id FROM orders WHERE batch_id = $1`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
