package payments

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

const ordersURL = "https://api.razorpay.com/v1/orders"

// RazorpayClient creates orders via the Razorpay Orders API so the
// supporter dashboard can open Razorpay Checkout against a real order id.
// https://razorpay.com/docs/api/orders/create/
type RazorpayClient struct {
	keyID      string
	keySecret  string
	httpClient *http.Client
}

func NewRazorpayClient(keyID, keySecret string) *RazorpayClient {
	return &RazorpayClient{
		keyID:      keyID,
		keySecret:  keySecret,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}
}

type Order struct {
	ID       string `json:"id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
}

// CreateOrder creates a Razorpay order for amountPaise (INR paise, i.e.
// rupees * 100). notes are attached to the order and echoed back on the
// payment.captured webhook — the caller must include a "batch_id" note so
// the webhook handler knows which batch to mark funded.
func (c *RazorpayClient) CreateOrder(ctx context.Context, amountPaise int, notes map[string]string) (Order, error) {
	if c.keyID == "" || c.keySecret == "" {
		return Order{}, fmt.Errorf("razorpay not configured: RAZORPAY_KEY_ID/RAZORPAY_KEY_SECRET are empty")
	}

	body, err := json.Marshal(map[string]any{
		"amount":          amountPaise,
		"currency":        "INR",
		"payment_capture": 1,
		"notes":           notes,
	})
	if err != nil {
		return Order{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ordersURL, bytes.NewReader(body))
	if err != nil {
		return Order{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.keyID, c.keySecret)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Order{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return Order{}, err
	}

	if resp.StatusCode >= 300 {
		return Order{}, fmt.Errorf("razorpay order create failed (%d): %s", resp.StatusCode, string(respBody))
	}

	var order Order
	if err := json.Unmarshal(respBody, &order); err != nil {
		return Order{}, err
	}
	return order, nil
}
