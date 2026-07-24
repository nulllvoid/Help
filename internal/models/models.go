// Package models defines the core domain entities shared across services.
package models

import "time"

type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderFunded    OrderStatus = "funded"
	OrderDelivered OrderStatus = "delivered"
	OrderCancelled OrderStatus = "cancelled"
)

type BatchFundingStatus string

const (
	BatchOpen       BatchFundingStatus = "open"       // still collecting orders
	BatchFunding    BatchFundingStatus = "funding"    // full, awaiting a supporter
	BatchFunded     BatchFundingStatus = "funded"     // paid for
	BatchDispatched BatchFundingStatus = "dispatched" // ordered + en route
	BatchDelivered  BatchFundingStatus = "delivered"
)

type User struct {
	ID             string    `json:"id" db:"id"`
	PhoneHash      string    `json:"-" db:"phone_hash"`
	PhoneEncrypted string    `json:"-" db:"phone_encrypted"`
	CreatedAt      time.Time `json:"created_at" db:"created_at"`
	LastOrderTime  time.Time `json:"last_order_time" db:"last_order_time"`
	IsBlocked      bool      `json:"is_blocked" db:"is_blocked"`
}

type Admin struct {
	ID           string    `json:"id" db:"id"`
	Username     string    `json:"username" db:"username"`
	PasswordHash string    `json:"-" db:"password_hash"`
	CreatedAt    time.Time `json:"created_at" db:"created_at"`
}

type Restaurant struct {
	ID     string `json:"id" db:"id"`
	Name   string `json:"name" db:"name"`
	Active bool   `json:"active" db:"active"`
}

type MenuItem struct {
	ID           string `json:"id" db:"id"`
	RestaurantID string `json:"restaurant_id" db:"restaurant_id"`
	Name         string `json:"name" db:"name"`
	PriceINR     int    `json:"price_inr" db:"price_inr"`
}

type Order struct {
	ID           string      `json:"id" db:"id"`
	UserID       string      `json:"user_id" db:"user_id"`
	RestaurantID string      `json:"restaurant_id" db:"restaurant_id"`
	ItemDetails  string      `json:"item_details" db:"item_details"`
	PriceINR     int         `json:"price_inr" db:"price_inr"`
	Status       OrderStatus `json:"status" db:"status"`
	BatchID      *string     `json:"batch_id,omitempty" db:"batch_id"`
	CreatedAt    time.Time   `json:"created_at" db:"created_at"`
}

type Batch struct {
	ID              string             `json:"id" db:"id"`
	RestaurantID    string             `json:"restaurant_id" db:"restaurant_id"`
	TotalCostINR    int                `json:"total_cost_inr" db:"total_cost_inr"`
	FundingStatus   BatchFundingStatus `json:"funding_status" db:"funding_status"`
	PaymentRef      *string            `json:"payment_ref,omitempty" db:"payment_ref"`
	AssignedAdminID *string            `json:"assigned_admin_id,omitempty" db:"assigned_admin_id"`
	DeliveryPoint   string             `json:"delivery_point" db:"delivery_point"`
	ETAMinutes      *int               `json:"eta_minutes,omitempty" db:"eta_minutes"`
	CreatedAt       time.Time          `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at" db:"updated_at"`
}
