// Command api serves the Phase 3 supporter dashboard API and the Phase 4
// admin tools: listing open batches, receiving the Razorpay funding
// webhook, and broadcasting dispatch notifications once an organizer
// places the real order through their own Swiggy/Zomato app.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"

	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/hashutil"
	"github.com/nulllvoid/help/internal/payments"
	"github.com/nulllvoid/help/internal/store"
	"github.com/nulllvoid/help/internal/whatsapp"
)

type server struct {
	cfg *config.Config
	db  *store.Store
	wa  *whatsapp.Client
}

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

	s := &server{
		cfg: cfg,
		db:  db,
		wa:  whatsapp.NewClient(cfg.WhatsAppPhoneNumberID, cfg.WhatsAppAccessToken),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/batches/open", withCORS(s.handleOpenBatches))
	mux.HandleFunc("/api/payments/razorpay/webhook", s.handleRazorpayWebhook)
	mux.HandleFunc("/api/admin/batches/dispatch", s.requireAdmin(s.handleDispatch))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	srv := &http.Server{Addr: ":" + cfg.APIPort, Handler: mux}

	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	log.Printf("api listening on :%s", cfg.APIPort)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}

func withCORS(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
		if r.Method == http.MethodOptions {
			return
		}
		next(w, r)
	}
}

func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if s.cfg.AdminAPIToken == "" || token != s.cfg.AdminAPIToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *server) handleOpenBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	batches, err := s.db.OpenBatches(r.Context())
	if err != nil {
		log.Printf("open batches: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, batches)
}

// razorpayEvent models the subset of a Razorpay "payment.captured" webhook
// event this handler needs. The batch being funded is looked up via the
// `notes.batch_id` field, which the supporter dashboard must attach when
// creating the Razorpay order/checkout session for a given batch.
type razorpayEvent struct {
	Event   string `json:"event"`
	Payload struct {
		Payment struct {
			Entity struct {
				ID    string            `json:"id"`
				Notes map[string]string `json:"notes"`
			} `json:"entity"`
		} `json:"payment"`
	} `json:"payload"`
}

func (s *server) handleRazorpayWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if !payments.VerifyRazorpaySignature(body, r.Header.Get("X-Razorpay-Signature"), s.cfg.RazorpayWebhookSecret) {
		log.Printf("rejected razorpay webhook: invalid signature")
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var ev razorpayEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	if ev.Event != "payment.captured" {
		w.WriteHeader(http.StatusOK)
		return
	}

	batchID := ev.Payload.Payment.Entity.Notes["batch_id"]
	if batchID == "" {
		log.Printf("payment.captured event missing batch_id note, payment=%s", ev.Payload.Payment.Entity.ID)
		w.WriteHeader(http.StatusOK)
		return
	}

	if err := s.db.MarkBatchFunded(r.Context(), batchID, ev.Payload.Payment.Entity.ID); err != nil {
		log.Printf("mark batch funded: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	if err := s.db.MarkOrdersFunded(r.Context(), batchID); err != nil {
		log.Printf("mark orders funded: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	w.WriteHeader(http.StatusOK)
}

type dispatchRequest struct {
	BatchID       string `json:"batch_id"`
	DeliveryPoint string `json:"delivery_point"`
	ETAMinutes    int    `json:"eta_minutes"`
}

// handleDispatch is called by an on-ground organizer once they've manually
// placed the real order through Swiggy/Zomato's own group-order feature.
// It records the delivery point/ETA and broadcasts a WhatsApp notification
// to every protester whose order is in the batch.
func (s *server) handleDispatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req dispatchRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || req.BatchID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	batch, err := s.db.DispatchBatch(r.Context(), req.BatchID, req.DeliveryPoint, req.ETAMinutes)
	if err != nil {
		log.Printf("dispatch batch: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Broadcasting is best-effort: a WhatsApp send failure for one
	// recipient must not block notifying the rest of the batch.
	userIDs, err := s.db.UsersForBatch(r.Context(), batch.ID)
	if err != nil {
		log.Printf("users for batch: %v", err)
	} else {
		go s.broadcastDispatch(userIDs, batch.DeliveryPoint, req.ETAMinutes)
	}

	writeJSON(w, http.StatusOK, batch)
}

func (s *server) broadcastDispatch(userIDs []string, deliveryPoint string, etaMinutes int) {
	ctx := context.Background()
	msg := fmt.Sprintf("Your food batch has been dispatched! Please gather at %s in %d minutes.", deliveryPoint, etaMinutes)

	for _, userID := range userIDs {
		encrypted, err := s.db.PhoneEncryptedByUserID(ctx, userID)
		if err != nil {
			log.Printf("dispatch broadcast: lookup phone for user %s: %v", userID, err)
			continue
		}
		phone, err := hashutil.DecryptPhone(encrypted, s.cfg.PhoneEncryptionKey)
		if err != nil {
			log.Printf("dispatch broadcast: decrypt phone for user %s: %v", userID, err)
			continue
		}
		if err := s.wa.SendText(phone, msg); err != nil {
			log.Printf("dispatch broadcast: send to user %s: %v", userID, err)
		}
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
