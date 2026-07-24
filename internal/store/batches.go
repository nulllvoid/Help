package store

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/nulllvoid/help/internal/models"
)

func (s *Store) CreateBatch(ctx context.Context, restaurantID string, totalCostINR int) (models.Batch, error) {
	var b models.Batch
	err := s.Pool.QueryRow(ctx,
		`INSERT INTO batches (restaurant_id, total_cost_inr, funding_status)
		 VALUES ($1, $2, 'open')
		 RETURNING id, restaurant_id, total_cost_inr, funding_status, payment_ref,
		           assigned_admin_id, delivery_point, eta_minutes, created_at, updated_at`,
		restaurantID, totalCostINR,
	).Scan(&b.ID, &b.RestaurantID, &b.TotalCostINR, &b.FundingStatus, &b.PaymentRef,
		&b.AssignedAdminID, &b.DeliveryPoint, &b.ETAMinutes, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

func (s *Store) GetBatch(ctx context.Context, batchID string) (models.Batch, error) {
	var b models.Batch
	err := s.Pool.QueryRow(ctx,
		`SELECT id, restaurant_id, total_cost_inr, funding_status, payment_ref,
		        assigned_admin_id, delivery_point, eta_minutes, created_at, updated_at
		 FROM batches WHERE id = $1`, batchID,
	).Scan(&b.ID, &b.RestaurantID, &b.TotalCostINR, &b.FundingStatus, &b.PaymentRef,
		&b.AssignedAdminID, &b.DeliveryPoint, &b.ETAMinutes, &b.CreatedAt, &b.UpdatedAt)
	return b, err
}

// FundedBatches returns batches paid for but not yet dispatched, for the
// admin dashboard's "ready to order" queue.
func (s *Store) FundedBatches(ctx context.Context) ([]models.Batch, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, restaurant_id, total_cost_inr, funding_status, payment_ref,
		        assigned_admin_id, delivery_point, eta_minutes, created_at, updated_at
		 FROM batches
		 WHERE funding_status = 'funded'
		 ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Batch
	for rows.Next() {
		var b models.Batch
		if err := rows.Scan(&b.ID, &b.RestaurantID, &b.TotalCostINR, &b.FundingStatus, &b.PaymentRef,
			&b.AssignedAdminID, &b.DeliveryPoint, &b.ETAMinutes, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// OpenBatches returns batches still awaiting a supporter, for the public
// dashboard.
func (s *Store) OpenBatches(ctx context.Context) ([]models.Batch, error) {
	rows, err := s.Pool.Query(ctx,
		`SELECT id, restaurant_id, total_cost_inr, funding_status, payment_ref,
		        assigned_admin_id, delivery_point, eta_minutes, created_at, updated_at
		 FROM batches
		 WHERE funding_status IN ('open', 'funding')
		 ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Batch
	for rows.Next() {
		var b models.Batch
		if err := rows.Scan(&b.ID, &b.RestaurantID, &b.TotalCostINR, &b.FundingStatus, &b.PaymentRef,
			&b.AssignedAdminID, &b.DeliveryPoint, &b.ETAMinutes, &b.CreatedAt, &b.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (s *Store) MarkBatchFunded(ctx context.Context, batchID, paymentRef string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE batches SET funding_status = 'funded', payment_ref = $1, updated_at = now() WHERE id = $2`,
		paymentRef, batchID)
	return err
}

func (s *Store) MarkOrdersFunded(ctx context.Context, batchID string) error {
	_, err := s.Pool.Exec(ctx,
		`UPDATE orders SET status = 'funded' WHERE batch_id = $1`, batchID)
	return err
}

func (s *Store) DispatchBatch(ctx context.Context, batchID, deliveryPoint string, etaMinutes int, adminID string) (models.Batch, error) {
	var b models.Batch
	err := s.Pool.QueryRow(ctx,
		`UPDATE batches
		 SET funding_status = 'dispatched', delivery_point = $1, eta_minutes = $2,
		     assigned_admin_id = $3, updated_at = now()
		 WHERE id = $4 AND funding_status = 'funded'
		 RETURNING id, restaurant_id, total_cost_inr, funding_status, payment_ref,
		           assigned_admin_id, delivery_point, eta_minutes, created_at, updated_at`,
		deliveryPoint, etaMinutes, adminID, batchID,
	).Scan(&b.ID, &b.RestaurantID, &b.TotalCostINR, &b.FundingStatus, &b.PaymentRef,
		&b.AssignedAdminID, &b.DeliveryPoint, &b.ETAMinutes, &b.CreatedAt, &b.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return models.Batch{}, ErrNotFound
	}
	return b, err
}
