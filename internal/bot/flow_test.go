package bot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nulllvoid/help/internal/hashutil"
	"github.com/nulllvoid/help/internal/models"
	"github.com/nulllvoid/help/internal/session"
	"github.com/nulllvoid/help/internal/whatsapp"
)

// --- fakes ---

type fakeStore struct {
	restaurants  []models.Restaurant
	menuItems    map[string][]models.MenuItem // restaurantID -> items
	itemsByID    map[string]models.MenuItem
	orders       []models.Order
	touchedUsers []string
}

func newFakeStore() *fakeStore {
	item := models.MenuItem{ID: "item-1", RestaurantID: "rest-1", Name: "Veg Biryani", PriceINR: 120}
	return &fakeStore{
		restaurants: []models.Restaurant{{ID: "rest-1", Name: "Restaurant A", Active: true}},
		menuItems:   map[string][]models.MenuItem{"rest-1": {item}},
		itemsByID:   map[string]models.MenuItem{"item-1": item},
	}
}

func (f *fakeStore) GetOrCreateUserByPhoneHash(ctx context.Context, phoneHash, phoneEncrypted string) (models.User, error) {
	return models.User{ID: "user-1", PhoneHash: phoneHash, PhoneEncrypted: phoneEncrypted}, nil
}

func (f *fakeStore) TouchLastOrderTime(ctx context.Context, userID string, t time.Time) error {
	f.touchedUsers = append(f.touchedUsers, userID)
	return nil
}

func (f *fakeStore) CreateOrder(ctx context.Context, userID, restaurantID, itemDetails string, priceINR int) (models.Order, error) {
	o := models.Order{ID: "order-1", UserID: userID, RestaurantID: restaurantID, ItemDetails: itemDetails, PriceINR: priceINR}
	f.orders = append(f.orders, o)
	return o, nil
}

func (f *fakeStore) ActiveRestaurants(ctx context.Context) ([]models.Restaurant, error) {
	return f.restaurants, nil
}

func (f *fakeStore) MenuItemsByRestaurant(ctx context.Context, restaurantID string) ([]models.MenuItem, error) {
	return f.menuItems[restaurantID], nil
}

func (f *fakeStore) MenuItem(ctx context.Context, id string) (models.MenuItem, error) {
	item, ok := f.itemsByID[id]
	if !ok {
		return models.MenuItem{}, errors.New("not found")
	}
	return item, nil
}

type fakeSession struct {
	states map[string]session.State
}

func newFakeSession() *fakeSession {
	return &fakeSession{states: map[string]session.State{}}
}

func (f *fakeSession) Get(ctx context.Context, phoneHash string) (session.State, error) {
	return f.states[phoneHash], nil
}

func (f *fakeSession) Set(ctx context.Context, phoneHash string, st session.State) error {
	f.states[phoneHash] = st
	return nil
}

func (f *fakeSession) Clear(ctx context.Context, phoneHash string) error {
	delete(f.states, phoneHash)
	return nil
}

type fakeRateLimiter struct {
	allowed  bool
	wait     time.Duration
	recorded []string
}

func (f *fakeRateLimiter) Allow(ctx context.Context, phoneHash string) (bool, time.Duration, error) {
	return f.allowed, f.wait, nil
}

func (f *fakeRateLimiter) Record(ctx context.Context, phoneHash string) error {
	f.recorded = append(f.recorded, phoneHash)
	return nil
}

type sentMessage struct {
	kind string // "text", "list", "buttons"
	to   string
	body string
}

type fakeWA struct {
	sent []sentMessage
}

func (f *fakeWA) SendText(to, body string) error {
	f.sent = append(f.sent, sentMessage{kind: "text", to: to, body: body})
	return nil
}

func (f *fakeWA) SendInteractiveList(to, bodyText, buttonLabel, sectionTitle string, rows []whatsapp.ListRow) error {
	f.sent = append(f.sent, sentMessage{kind: "list", to: to, body: bodyText})
	return nil
}

func (f *fakeWA) SendInteractiveButtons(to, bodyText string, buttons []whatsapp.Button) error {
	f.sent = append(f.sent, sentMessage{kind: "buttons", to: to, body: bodyText})
	return nil
}

// --- helpers ---

const testPhone = "919876543210"

func newTestFlow() (*Flow, *fakeStore, *fakeSession, *fakeRateLimiter, *fakeWA) {
	st := newFakeStore()
	sess := newFakeSession()
	rl := &fakeRateLimiter{allowed: true}
	wa := &fakeWA{}
	key := make([]byte, 32)

	flow := &Flow{
		Store:              st,
		Session:            sess,
		RateLimiter:        rl,
		WA:                 wa,
		PhoneHashSalt:      "test-salt",
		PhoneEncryptionKey: key,
	}
	return flow, st, sess, rl, wa
}

// --- tests ---

func TestTriggerSendsMenuAndSetsSession(t *testing.T) {
	flow, _, sess, _, wa := newTestFlow()

	err := flow.Handle(context.Background(), testPhone, whatsapp.InboundMessage{
		Type: "text",
		Text: struct {
			Body string `json:"body"`
		}{Body: "hungry"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(wa.sent) != 1 || wa.sent[0].kind != "list" {
		t.Fatalf("expected one interactive list message, got %+v", wa.sent)
	}

	phoneHash := hashPhoneForTest(t, flow)
	st := sess.states[phoneHash]
	if st.Step != session.StepAwaitingMenuChoice {
		t.Errorf("expected session step %q, got %q", session.StepAwaitingMenuChoice, st.Step)
	}
}

func TestTriggerRateLimited(t *testing.T) {
	flow, _, _, rl, wa := newTestFlow()
	rl.allowed = false
	rl.wait = 90 * time.Minute

	err := flow.Handle(context.Background(), testPhone, whatsapp.InboundMessage{
		Type: "text",
		Text: struct {
			Body string `json:"body"`
		}{Body: "hungry"},
	})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(wa.sent) != 1 || wa.sent[0].kind != "text" {
		t.Fatalf("expected one rejection text message, got %+v", wa.sent)
	}
}

func TestMenuSelectionSendsConfirmButtons(t *testing.T) {
	flow, _, sess, _, wa := newTestFlow()
	phoneHash := hashPhoneForTest(t, flow)
	sess.states[phoneHash] = session.State{Step: session.StepAwaitingMenuChoice}

	msg := whatsapp.InboundMessage{Type: "interactive"}
	msg.Interactive.Type = "list_reply"
	msg.Interactive.ListReply.ID = "item-1"
	msg.Interactive.ListReply.Title = "Veg Biryani"

	if err := flow.Handle(context.Background(), testPhone, msg); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(wa.sent) != 1 || wa.sent[0].kind != "buttons" {
		t.Fatalf("expected one buttons message, got %+v", wa.sent)
	}

	st := sess.states[phoneHash]
	if st.Step != session.StepAwaitingConfirm || st.PriceINR != 120 {
		t.Errorf("unexpected session state after menu selection: %+v", st)
	}
}

func TestConfirmationCreatesOrderAndClearsSession(t *testing.T) {
	flow, st, sess, rl, wa := newTestFlow()
	phoneHash := hashPhoneForTest(t, flow)
	sess.states[phoneHash] = session.State{
		Step:         session.StepAwaitingConfirm,
		RestaurantID: "rest-1",
		MenuItemID:   "item-1",
		MenuItemName: "Veg Biryani",
		PriceINR:     120,
	}

	msg := whatsapp.InboundMessage{Type: "interactive"}
	msg.Interactive.Type = "button_reply"
	msg.Interactive.ButtonReply.ID = "confirm"

	if err := flow.Handle(context.Background(), testPhone, msg); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(st.orders) != 1 || st.orders[0].PriceINR != 120 {
		t.Fatalf("expected one order created with price 120, got %+v", st.orders)
	}
	if len(rl.recorded) != 1 {
		t.Errorf("expected rate limiter to record the order, got %v", rl.recorded)
	}
	if _, exists := sess.states[phoneHash]; exists {
		t.Errorf("expected session to be cleared after confirmation")
	}
	if len(wa.sent) != 1 || wa.sent[0].kind != "text" {
		t.Fatalf("expected one confirmation text message, got %+v", wa.sent)
	}
}

func TestCancellationClearsSessionWithoutCreatingOrder(t *testing.T) {
	flow, st, sess, _, wa := newTestFlow()
	phoneHash := hashPhoneForTest(t, flow)
	sess.states[phoneHash] = session.State{
		Step:         session.StepAwaitingConfirm,
		RestaurantID: "rest-1",
		MenuItemID:   "item-1",
		MenuItemName: "Veg Biryani",
		PriceINR:     120,
	}

	msg := whatsapp.InboundMessage{Type: "interactive"}
	msg.Interactive.Type = "button_reply"
	msg.Interactive.ButtonReply.ID = "cancel"

	if err := flow.Handle(context.Background(), testPhone, msg); err != nil {
		t.Fatalf("Handle: %v", err)
	}

	if len(st.orders) != 0 {
		t.Fatalf("expected no order to be created on cancel, got %+v", st.orders)
	}
	if _, exists := sess.states[phoneHash]; exists {
		t.Errorf("expected session to be cleared after cancel")
	}
	if len(wa.sent) != 1 || wa.sent[0].kind != "text" {
		t.Fatalf("expected one cancellation text message, got %+v", wa.sent)
	}
}

func hashPhoneForTest(t *testing.T, flow *Flow) string {
	t.Helper()
	return hashutil.HashPhone(testPhone, flow.PhoneHashSalt)
}
