// Package ratelimit enforces per-user order limits so a single phone
// number (or malicious script) cannot flood the batch queue and drain
// supporter funds.
package ratelimit

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	rdb    *redis.Client
	window time.Duration
}

func New(addr, password string, window time.Duration) *Limiter {
	return &Limiter{
		rdb: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
		}),
		window: window,
	}
}

func (l *Limiter) Close() error {
	return l.rdb.Close()
}

// Allow reports whether phoneHash may place a new order right now. If the
// most recent order fell within the configured window, it returns false
// along with the remaining wait time.
func (l *Limiter) Allow(ctx context.Context, phoneHash string) (bool, time.Duration, error) {
	key := fmt.Sprintf("ratelimit:order:%s", phoneHash)
	ttl, err := l.rdb.TTL(ctx, key).Result()
	if err != nil {
		return false, 0, err
	}
	if ttl > 0 {
		return false, ttl, nil
	}
	return true, 0, nil
}

// Record marks that phoneHash has just placed an order, starting a new
// rate-limit window.
func (l *Limiter) Record(ctx context.Context, phoneHash string) error {
	key := fmt.Sprintf("ratelimit:order:%s", phoneHash)
	return l.rdb.Set(ctx, key, "1", l.window).Err()
}
