// Command webhook is the Go webhook receiver described in Phase 1: it
// terminates Meta's WhatsApp webhook, verifies the request signature,
// publishes the raw payload to Kafka, and returns 200 OK immediately so
// Meta never times out and retries mid-spike.
package main

import (
	"context"
	"io"
	"log"
	"net/http"
	"os/signal"
	"syscall"

	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/kafkabus"
	"github.com/nulllvoid/help/internal/whatsapp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	producer := kafkabus.NewProducer(cfg.KafkaBrokers, cfg.KafkaTopicIncoming)
	defer producer.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/webhook", handleWebhook(cfg, producer))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: ":" + cfg.WebhookPort, Handler: mux}

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	log.Printf("webhook receiver listening on :%s", cfg.WebhookPort)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func handleWebhook(cfg *config.Config, producer *kafkabus.Producer) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			// Meta's one-time subscription handshake.
			// https://developers.facebook.com/docs/graph-api/webhooks/getting-started#verification-requests
			q := r.URL.Query()
			if q.Get("hub.verify_token") == cfg.WhatsAppVerifyToken {
				w.Write([]byte(q.Get("hub.challenge")))
				return
			}
			w.WriteHeader(http.StatusForbidden)

		case http.MethodPost:
			body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}

			if !whatsapp.VerifySignature(body, r.Header.Get("X-Hub-Signature-256"), cfg.WhatsAppAppSecret) {
				log.Printf("rejected webhook: invalid signature")
				w.WriteHeader(http.StatusUnauthorized)
				return
			}

			// Publish first, ack second: Meta gets 200 OK as soon as the
			// payload is durably queued, keeping this handler cheap even
			// under a burst of simultaneous requests.
			if err := producer.Publish(r.Context(), nil, body); err != nil {
				log.Printf("kafka publish failed: %v", err)
				w.WriteHeader(http.StatusInternalServerError)
				return
			}

			w.WriteHeader(http.StatusOK)

		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}
}
