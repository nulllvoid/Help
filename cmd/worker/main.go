// Command worker consumes whatsapp_incoming_messages from Kafka and runs
// the bot conversation flow against Postgres/Redis, decoupled from the
// webhook receiver's request path.
package main

import (
	"context"
	"encoding/json"
	"log"
	"os/signal"
	"syscall"
	"time"

	"github.com/nulllvoid/help/internal/bot"
	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/kafkabus"
	"github.com/nulllvoid/help/internal/ratelimit"
	"github.com/nulllvoid/help/internal/session"
	"github.com/nulllvoid/help/internal/store"
	"github.com/nulllvoid/help/internal/whatsapp"
)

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

	sess := session.New(cfg.RedisAddr, cfg.RedisPassword)
	defer sess.Close()

	limiter := ratelimit.New(cfg.RedisAddr, cfg.RedisPassword, time.Duration(cfg.OrderRateLimitWindowHours)*time.Hour)
	defer limiter.Close()

	waClient := whatsapp.NewClient(cfg.WhatsAppPhoneNumberID, cfg.WhatsAppAccessToken)

	flow := &bot.Flow{
		Store:              db,
		Session:            sess,
		RateLimiter:        limiter,
		WA:                 waClient,
		PhoneHashSalt:      cfg.PhoneHashSalt,
		PhoneEncryptionKey: cfg.PhoneEncryptionKey,
	}

	consumer := kafkabus.NewConsumer(cfg.KafkaBrokers, cfg.KafkaTopicIncoming, "whatsapp-bot-worker")
	defer consumer.Close()

	log.Println("worker started, consuming", cfg.KafkaTopicIncoming)
	for {
		select {
		case <-ctx.Done():
			log.Println("worker shutting down")
			return
		default:
		}

		msg, err := consumer.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("kafka read error: %v", err)
			continue
		}

		var payload whatsapp.InboundPayload
		if err := json.Unmarshal(msg.Value, &payload); err != nil {
			log.Printf("invalid payload: %v", err)
			continue
		}

		for _, im := range payload.Messages() {
			if err := flow.Handle(ctx, im.From, im); err != nil {
				log.Printf("flow handle error (from=%s): %v", im.From, err)
			}
		}
	}
}
