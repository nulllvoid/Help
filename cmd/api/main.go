// Command api serves the Phase 3 supporter dashboard API and the Phase 4
// admin tools: listing open batches, creating Razorpay orders, receiving
// the Razorpay funding webhook, admin login, and broadcasting dispatch
// notifications once an organizer places the real order through their own
// Swiggy/Zomato app.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/nulllvoid/help/internal/auth"
	"github.com/nulllvoid/help/internal/config"
	"github.com/nulllvoid/help/internal/hashutil"
	"github.com/nulllvoid/help/internal/payments"
	"github.com/nulllvoid/help/internal/store"
	"github.com/nulllvoid/help/internal/whatsapp"
)

const adminTokenTTL = 12 * time.Hour

type server struct {
	cfg      *config.Config
	db       *store.Store
	wa       *whatsapp.Client
	razorpay *payments.RazorpayClient
}

type ctxKey string

const ctxAdminID ctxKey = "admin_id"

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
		cfg:      cfg,
		db:       db,
		wa:       whatsapp.NewClient(cfg.WhatsAppPhoneNumberID, cfg.WhatsAppAccessToken),
		razorpay: payments.NewRazorpayClient(cfg.RazorpayKeyID, cfg.RazorpayKeySecret),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/api/batches/open", withCORS(s.handleOpenBatches))
	mux.HandleFunc("/api/payments/order", withCORS(s.handleCreatePaymentOrder))
	mux.HandleFunc("/api/payments/razorpay/webhook", s.handleRazorpayWebhook)
	mux.HandleFunc("/api/admin/login", withCORS(s.handleAdminLogin))
	mux.HandleFunc("/api/admin/batches/funded", withCORS(s.requireAdmin(s.handleFundedBatches)))
	mux.HandleFunc("/api/admin/batches/dispatch", withCORS(s.requireAdmin(s.handleDispatch)))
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
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			return
		}
		next(w, r)
	}
}

// requireAdmin validates the Bearer token issued by /api/admin/login and
// injects the authenticated admin's ID into the request context so
// handlers can attribute actions (e.g. who dispatched a batch) to a real
// account instead of a single shared secret.
func (s *server) requireAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		claims, err := auth.ParseToken(s.cfg.AdminJWTSecret, token)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), ctxAdminID, claims.AdminID)
		next(w, r.WithContext(ctx))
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

type createOrderRequest struct {
	BatchID string `json:"batch_id"`
}

type createOrderResponse struct {
	OrderID  string `json:"order_id"`
	Amount   int    `json:"amount"`
	Currency string `json:"currency"`
	KeyID    string `json:"key_id"`
	BatchID  string `json:"batch_id"`
}

// handleCreatePaymentOrder creates a Razorpay order for a batch's total
// cost so the dashboard can open Razorpay Checkout against a real order id.
// The batch is only actually marked funded once the signed webhook below
// confirms payment — this endpoint never touches funding_status itself.
func (s *server) handleCreatePaymentOrder(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req createOrderRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil || req.BatchID == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	batch, err := s.db.GetBatch(r.Context(), req.BatchID)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	if batch.FundingStatus != "open" && batch.FundingStatus != "funding" {
		http.Error(w, "batch is not open for funding", http.StatusConflict)
		return
	}

	order, err := s.razorpay.CreateOrder(r.Context(), batch.TotalCostINR*100, map[string]string{"batch_id": batch.ID})
	if err != nil {
		log.Printf("create razorpay order: %v", err)
		w.WriteHeader(http.StatusBadGateway)
		return
	}

	writeJSON(w, http.StatusOK, createOrderResponse{
		OrderID:  order.ID,
		Amount:   order.Amount,
		Currency: order.Currency,
		KeyID:    s.cfg.RazorpayKeyID,
		BatchID:  batch.ID,
	})
}

// razorpayEvent models the subset of a Razorpay "payment.captured" webhook
// event this handler needs. The batch being funded is looked up via the
// `notes.batch_id` field, which handleCreatePaymentOrder attaches when
// creating the order for a given batch.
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

type adminLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type adminLoginResponse struct {
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

func (s *server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req adminLoginRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	admin, err := s.db.GetAdminByUsername(r.Context(), req.Username)
	if err != nil {
		// Same response whether the username doesn't exist or the
		// password is wrong, so login can't be used to enumerate admins.
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if !auth.CheckPassword(admin.PasswordHash, req.Password) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	token, err := auth.CreateToken(s.cfg.AdminJWTSecret, admin.ID, admin.Username, adminTokenTTL)
	if err != nil {
		log.Printf("create admin token: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	writeJSON(w, http.StatusOK, adminLoginResponse{
		Token:     token,
		ExpiresAt: time.Now().Add(adminTokenTTL).Unix(),
	})
}

func (s *server) handleFundedBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	batches, err := s.db.FundedBatches(r.Context())
	if err != nil {
		log.Printf("funded batches: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, batches)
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

	adminID, _ := r.Context().Value(ctxAdminID).(string)

	batch, err := s.db.DispatchBatch(r.Context(), req.BatchID, req.DeliveryPoint, req.ETAMinutes, adminID)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			http.Error(w, "batch not found or not in funded state", http.StatusConflict)
			return
		}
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
