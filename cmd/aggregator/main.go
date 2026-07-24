// Command aggregator is the Phase 3 background worker: it periodically
// scans PostgreSQL for pending orders and groups them by restaurant into
// batches of a manageable size for a single delivery partner.
package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/store"
)

const scanInterval = 30 * time.Second

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := store.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	log.Printf("aggregator started, batch target size=%d, scan interval=%s", cfg.BatchTargetSize, scanInterval)

	ticker := time.NewTicker(scanInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			log.Println("aggregator shutting down")
			return
		case <-ticker.C:
			if err := runOnce(ctx, db, cfg.BatchTargetSize); err != nil {
				log.Printf("aggregation pass failed: %v", err)
			}
		}
	}
}

func runOnce(ctx context.Context, db *store.Store, targetSize int) error {
	restaurantIDs, err := db.DistinctPendingRestaurants(ctx)
	if err != nil {
		return err
	}

	for _, restaurantID := range restaurantIDs {
		for {
			orders, err := db.PendingByRestaurant(ctx, restaurantID, targetSize)
			if err != nil {
				return err
			}
			// Only cut a batch once it's full; partial groups wait for
			// the next pass so a single early order isn't stranded alone
			// with nobody able to fund it economically.
			if len(orders) < targetSize {
				break
			}

			total := 0
			orderIDs := make([]string, 0, len(orders))
			for _, o := range orders {
				orderIDs = append(orderIDs, o.ID)
				total += o.PriceINR
			}

			batch, err := db.CreateBatch(ctx, restaurantID, total)
			if err != nil {
				return err
			}
			if err := db.AssignOrdersToBatch(ctx, orderIDs, batch.ID); err != nil {
				return err
			}

			log.Printf("created batch %s for restaurant %s with %d orders", batch.ID, restaurantID, len(orderIDs))
		}
	}

	return nil
}
