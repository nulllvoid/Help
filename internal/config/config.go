// Package config loads process configuration from environment variables.
package config

import (
	"encoding/base64"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	// WhatsApp
	WhatsAppPhoneNumberID string
	WhatsAppAccessToken   string
	WhatsAppAppSecret     string
	WhatsAppVerifyToken   string

	// Postgres
	DatabaseURL string

	// Redis
	RedisAddr     string
	RedisPassword string

	// Kafka
	KafkaBrokers       []string
	KafkaTopicIncoming string

	// Security
	PhoneHashSalt      string
	PhoneEncryptionKey []byte // 32 bytes, base64-encoded in the environment, for AES-256-GCM

	// Business rules
	OrderRateLimitWindowHours int
	BatchTargetSize           int

	// Payments
	RazorpayKeyID         string
	RazorpayKeySecret     string
	RazorpayWebhookSecret string

	// HTTP
	WebhookPort string
	APIPort     string

	// Admin dashboard auth (per-admin accounts; see internal/auth)
	AdminJWTSecret []byte
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return i
}

// Load reads configuration from the environment. It does not fail on missing
// optional values (e.g. payment gateway keys) so individual services can run
// without every integration configured during local development.
func Load() (*Config, error) {
	cfg := &Config{
		WhatsAppPhoneNumberID: os.Getenv("WHATSAPP_PHONE_NUMBER_ID"),
		WhatsAppAccessToken:   os.Getenv("WHATSAPP_ACCESS_TOKEN"),
		WhatsAppAppSecret:     os.Getenv("WHATSAPP_APP_SECRET"),
		WhatsAppVerifyToken:   os.Getenv("WHATSAPP_VERIFY_TOKEN"),

		DatabaseURL: getEnv("DATABASE_URL", "postgres://postgres:postgres@localhost:5432/foodaid?sslmode=disable"),

		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),

		KafkaBrokers:       []string{getEnv("KAFKA_BROKERS", "localhost:9092")},
		KafkaTopicIncoming: getEnv("KAFKA_TOPIC_INCOMING", "whatsapp_incoming_messages"),

		PhoneHashSalt: os.Getenv("PHONE_HASH_SALT"),

		OrderRateLimitWindowHours: getEnvInt("ORDER_RATE_LIMIT_WINDOW_HOURS", 4),
		BatchTargetSize:           getEnvInt("BATCH_TARGET_SIZE", 12),

		RazorpayKeyID:         os.Getenv("RAZORPAY_KEY_ID"),
		RazorpayKeySecret:     os.Getenv("RAZORPAY_KEY_SECRET"),
		RazorpayWebhookSecret: os.Getenv("RAZORPAY_WEBHOOK_SECRET"),

		WebhookPort: getEnv("WEBHOOK_PORT", "8080"),
		APIPort:     getEnv("API_PORT", "8081"),
	}

	if cfg.PhoneHashSalt == "" {
		return nil, fmt.Errorf("PHONE_HASH_SALT must be set: phone numbers must never be hashed with a default/empty salt")
	}

	keyB64 := os.Getenv("PHONE_ENCRYPTION_KEY")
	if keyB64 == "" {
		return nil, fmt.Errorf("PHONE_ENCRYPTION_KEY must be set: base64-encoded 32-byte AES-256 key")
	}
	key, err := base64.StdEncoding.DecodeString(keyB64)
	if err != nil {
		return nil, fmt.Errorf("PHONE_ENCRYPTION_KEY must be valid base64: %w", err)
	}
	if len(key) != 32 {
		return nil, fmt.Errorf("PHONE_ENCRYPTION_KEY must decode to exactly 32 bytes, got %d", len(key))
	}
	cfg.PhoneEncryptionKey = key

	jwtSecret := os.Getenv("ADMIN_JWT_SECRET")
	if jwtSecret == "" {
		return nil, fmt.Errorf("ADMIN_JWT_SECRET must be set: random 32+ byte secret for signing admin session tokens")
	}
	cfg.AdminJWTSecret = []byte(jwtSecret)

	return cfg, nil
}
