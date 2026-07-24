// Package session manages ephemeral WhatsApp conversation state in Redis.
package session

import (
	"context"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

type Step string

const (
	StepNone               Step = ""
	StepAwaitingMenuChoice Step = "awaiting_menu_selection"
	StepAwaitingConfirm    Step = "awaiting_confirmation"
)

// State is the conversation state tracked per user (keyed by phone hash)
// while they move through the bot flow.
type State struct {
	Step         Step   `json:"step"`
	RestaurantID string `json:"restaurant_id,omitempty"`
	MenuItemID   string `json:"menu_item_id,omitempty"`
	MenuItemName string `json:"menu_item_name,omitempty"`
	PriceINR     int    `json:"price_inr,omitempty"`
}

const ttl = 30 * time.Minute

type Store struct {
	rdb *redis.Client
}

func New(addr, password string) *Store {
	return &Store{
		rdb: redis.NewClient(&redis.Options{
			Addr:     addr,
			Password: password,
		}),
	}
}

func (s *Store) Close() error {
	return s.rdb.Close()
}

func key(phoneHash string) string {
	return "session:" + phoneHash
}

func (s *Store) Get(ctx context.Context, phoneHash string) (State, error) {
	raw, err := s.rdb.Get(ctx, key(phoneHash)).Bytes()
	if err == redis.Nil {
		return State{Step: StepNone}, nil
	}
	if err != nil {
		return State{}, err
	}
	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, err
	}
	return st, nil
}

func (s *Store) Set(ctx context.Context, phoneHash string, st State) error {
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.rdb.Set(ctx, key(phoneHash), raw, ttl).Err()
}

func (s *Store) Clear(ctx context.Context, phoneHash string) error {
	return s.rdb.Del(ctx, key(phoneHash)).Err()
}
