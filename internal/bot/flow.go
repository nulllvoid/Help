// Package bot implements the WhatsApp conversation state machine described
// in Phase 2 of the execution plan: trigger keyword -> rate-limit check ->
// interactive restaurant/menu selection -> confirmation -> queued order.
// Every step after the trigger keyword is a tap (list or button reply),
// never free text, to minimize friction and network payload.
package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/nulllvoid/help/internal/hashutil"
	"github.com/nulllvoid/help/internal/models"
	"github.com/nulllvoid/help/internal/session"
	"github.com/nulllvoid/help/internal/whatsapp"
)

const triggerKeyword = "hungry"

// The interfaces below are the minimal slice of internal/store,
// internal/session, internal/ratelimit and internal/whatsapp that Flow
// needs. *store.Store, *session.Store, *ratelimit.Limiter and
// *whatsapp.Client all satisfy them already (structural typing, no changes
// needed there) — the interfaces exist purely so flow_test.go can supply
// lightweight fakes instead of real Postgres/Redis/WhatsApp connections.

type dataStore interface {
	GetOrCreateUserByPhoneHash(ctx context.Context, phoneHash, phoneEncrypted string) (models.User, error)
	TouchLastOrderTime(ctx context.Context, userID string, t time.Time) error
	CreateOrder(ctx context.Context, userID, restaurantID, itemDetails string, priceINR int) (models.Order, error)
	ActiveRestaurants(ctx context.Context) ([]models.Restaurant, error)
	MenuItemsByRestaurant(ctx context.Context, restaurantID string) ([]models.MenuItem, error)
	MenuItem(ctx context.Context, id string) (models.MenuItem, error)
}

type sessionStore interface {
	Get(ctx context.Context, phoneHash string) (session.State, error)
	Set(ctx context.Context, phoneHash string, st session.State) error
	Clear(ctx context.Context, phoneHash string) error
}

type rateLimiter interface {
	Allow(ctx context.Context, phoneHash string) (bool, time.Duration, error)
	Record(ctx context.Context, phoneHash string) error
}

type waSender interface {
	SendText(to, body string) error
	SendInteractiveList(to, bodyText, buttonLabel, sectionTitle string, rows []whatsapp.ListRow) error
	SendInteractiveButtons(to, bodyText string, buttons []whatsapp.Button) error
}

type Flow struct {
	Store              dataStore
	Session            sessionStore
	RateLimiter        rateLimiter
	WA                 waSender
	PhoneHashSalt      string
	PhoneEncryptionKey []byte
}

// Handle processes one inbound WhatsApp message. `from` is the sender's raw
// phone number as delivered by Meta. It is never persisted in the clear:
// only a one-way hash (for lookup) and an AES-GCM ciphertext (so the system
// can message the user again later, e.g. a dispatch broadcast) are stored.
func (f *Flow) Handle(ctx context.Context, from string, msg whatsapp.InboundMessage) error {
	phoneHash := hashutil.HashPhone(from, f.PhoneHashSalt)
	phoneEncrypted, err := hashutil.EncryptPhone(from, f.PhoneEncryptionKey)
	if err != nil {
		return fmt.Errorf("encrypt phone: %w", err)
	}

	user, err := f.Store.GetOrCreateUserByPhoneHash(ctx, phoneHash, phoneEncrypted)
	if err != nil {
		return fmt.Errorf("get or create user: %w", err)
	}
	if user.IsBlocked {
		return nil
	}

	st, err := f.Session.Get(ctx, phoneHash)
	if err != nil {
		return fmt.Errorf("get session: %w", err)
	}

	switch {
	case isTrigger(msg):
		return f.handleTrigger(ctx, from, phoneHash)

	case st.Step == session.StepAwaitingMenuChoice && msg.Type == "interactive" && msg.Interactive.Type == "list_reply":
		return f.handleMenuSelection(ctx, from, phoneHash, st, msg.Interactive.ListReply.ID, msg.Interactive.ListReply.Title)

	case st.Step == session.StepAwaitingConfirm && msg.Type == "interactive" && msg.Interactive.Type == "button_reply":
		return f.handleConfirmation(ctx, from, phoneHash, user.ID, st, msg.Interactive.ButtonReply.ID)

	default:
		// Unrecognized input outside a known flow step; nudge the user
		// back to the entry point rather than silently dropping it.
		return f.WA.SendText(from, fmt.Sprintf(`Send "%s" to request a food batch.`, triggerKeyword))
	}
}

func isTrigger(msg whatsapp.InboundMessage) bool {
	return msg.Type == "text" && strings.EqualFold(strings.TrimSpace(msg.Text.Body), triggerKeyword)
}

func (f *Flow) handleTrigger(ctx context.Context, from, phoneHash string) error {
	allowed, wait, err := f.RateLimiter.Allow(ctx, phoneHash)
	if err != nil {
		return fmt.Errorf("rate limit check: %w", err)
	}
	if !allowed {
		mins := int(wait.Round(time.Minute) / time.Minute)
		return f.WA.SendText(from, fmt.Sprintf(
			"You've already requested a batch recently. Please try again in about %d minutes so everyone gets a fair turn.", mins))
	}

	restaurants, err := f.Store.ActiveRestaurants(ctx)
	if err != nil {
		return fmt.Errorf("list restaurants: %w", err)
	}
	if len(restaurants) == 0 {
		return f.WA.SendText(from, "No restaurants are available right now. Please try again shortly.")
	}

	rows := make([]whatsapp.ListRow, 0, len(restaurants))
	for _, r := range restaurants {
		items, err := f.Store.MenuItemsByRestaurant(ctx, r.ID)
		if err != nil {
			return fmt.Errorf("list menu items: %w", err)
		}
		for _, item := range items {
			rows = append(rows, whatsapp.ListRow{
				ID:          item.ID,
				Title:       item.Name,
				Description: fmt.Sprintf("%s · ₹%d", r.Name, item.PriceINR),
			})
		}
	}

	if err := f.WA.SendInteractiveList(from, "Pick what you'd like — a supporter will fund your batch.",
		"View Menu", "Available Now", rows); err != nil {
		return fmt.Errorf("send menu: %w", err)
	}

	return f.Session.Set(ctx, phoneHash, session.State{Step: session.StepAwaitingMenuChoice})
}

func (f *Flow) handleMenuSelection(ctx context.Context, from, phoneHash string, st session.State, itemID, itemTitle string) error {
	item, err := f.Store.MenuItem(ctx, itemID)
	if err != nil {
		return f.WA.SendText(from, "That item is no longer available. Please start over by sending \"hungry\".")
	}

	st.Step = session.StepAwaitingConfirm
	st.RestaurantID = item.RestaurantID
	st.MenuItemID = item.ID
	st.MenuItemName = itemTitle
	st.PriceINR = item.PriceINR

	if err := f.WA.SendInteractiveButtons(from,
		fmt.Sprintf("Confirm your request: %s (₹%d)?", itemTitle, item.PriceINR),
		[]whatsapp.Button{{ID: "confirm", Title: "Confirm"}, {ID: "cancel", Title: "Cancel"}},
	); err != nil {
		return fmt.Errorf("send confirmation: %w", err)
	}

	return f.Session.Set(ctx, phoneHash, st)
}

func (f *Flow) handleConfirmation(ctx context.Context, from, phoneHash, userID string, st session.State, buttonID string) error {
	defer f.Session.Clear(ctx, phoneHash)

	if buttonID != "confirm" {
		return f.WA.SendText(from, `Request cancelled. Send "hungry" any time to start again.`)
	}

	if _, err := f.Store.CreateOrder(ctx, userID, st.RestaurantID, st.MenuItemName, st.PriceINR); err != nil {
		return fmt.Errorf("create order: %w", err)
	}
	if err := f.RateLimiter.Record(ctx, phoneHash); err != nil {
		return fmt.Errorf("record rate limit: %w", err)
	}
	if err := f.Store.TouchLastOrderTime(ctx, userID, time.Now()); err != nil {
		return fmt.Errorf("touch last order time: %w", err)
	}

	return f.WA.SendText(from, "Your request is queued. You will be notified when a supporter funds this batch.")
}
