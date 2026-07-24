# WhatsApp Food Aggregation Platform

A WhatsApp-based food ordering bot for high-density gathering points (e.g.
Jantar Mantar), aggregating individual requests into batches that external
supporters can fund, then bridging the funded batch to real delivery via a
human organizer's own Swiggy/Zomato "Group Order" feature.

This repo implements the architecture from the technical execution plan in
four phases. **Phase 1 and 2 are functionally complete. Phase 3 and 4 are a
working MVP with clearly marked stubs** where a real integration (payment
checkout, production auth) needs credentials this repo can't hold.

## Architecture

```
WhatsApp user
     │ webhook (POST, X-Hub-Signature-256 verified)
     ▼
cmd/webhook  ──publish──▶  Kafka: whatsapp_incoming_messages
                                   │
                                   ▼
                            cmd/worker (consumer)
                                   │
                    ┌──────────────┼──────────────┐
                    ▼              ▼              ▼
                 Redis         Postgres      WhatsApp API
              (session +      (users,        (send reply)
               rate limit)   orders,
                              batches)
                                   ▲
                                   │ groups pending orders into batches
                            cmd/aggregator (periodic scan)
                                   │
                                   ▼
                              cmd/api ──▶ web/ (Next.js supporter dashboard)
                                   ▲
                                   │ payment webhook (Razorpay, HMAC-verified)
                              Razorpay
                                   │
                              admin dispatch endpoint ──▶ broadcasts
                                                            WhatsApp
                                                            "dispatched"
                                                            message
```

### Services (`cmd/`)

| Service       | Role |
|---------------|------|
| `webhook`     | Terminates Meta's webhook, verifies `X-Hub-Signature-256`, publishes the raw payload to Kafka, returns `200 OK` immediately so Meta never retries mid-spike. |
| `worker`      | Kafka consumer. Runs the bot conversation state machine (`internal/bot`) against Postgres/Redis and sends replies via the WhatsApp Cloud API. |
| `aggregator`  | Periodic (30s) scan that groups unbatched pending orders into `Batches` of `BATCH_TARGET_SIZE` per restaurant. |
| `api`         | Public `GET /api/batches/open` for the dashboard; Razorpay webhook (`POST /api/payments/razorpay/webhook`, HMAC-verified) that marks a batch funded; admin-only `POST /api/admin/batches/dispatch` that records delivery details and broadcasts a WhatsApp notification to everyone in the batch. |

### Bot flow (Phase 2)

1. User texts the trigger keyword `hungry`.
2. Redis-backed rate limiter allows at most one order per `ORDER_RATE_LIMIT_WINDOW_HOURS` (default 4) per phone number.
3. Bot sends a WhatsApp Interactive List of available restaurant/menu items — every step after the trigger is a tap, never free text.
4. User taps an item, bot sends Confirm/Cancel buttons.
5. On confirm, an `Order` is written as `pending` and the user is told they're queued.

### Data model (Postgres, see `migrations/`)

`users`, `restaurants`, `menu_items`, `orders`, `batches` — matching the
plan's schema, with one deliberate addition: **`orders.price_inr`** is
snapshotted from the menu item at order time so the aggregator can compute
`batches.total_cost_inr` without re-joining menu data later.

### Security notes / a resolved design tension

The plan's security section calls for one-way hashing of phone numbers,
but Phase 4 requires messaging users again later (dispatch broadcasts) from
nothing but a stored `user_id` — a one-way hash cannot be reversed. This repo
resolves that by storing **both**:

- `users.phone_hash` — HMAC-SHA256(phone, `PHONE_HASH_SALT`), used only for
  lookup/dedup. A raw DB read of this column reveals nothing.
- `users.phone_encrypted` — AES-256-GCM ciphertext, decrypted only inside
  the service process (never logged) at the moment a message needs to be
  sent. Requires `PHONE_ENCRYPTION_KEY` (base64, 32 bytes).

Both secrets must be set (see `.env.example`); `internal/config` refuses to
start without them rather than silently hashing/encrypting with an empty key.

Webhook signature verification (`internal/whatsapp/webhook.go`) and Razorpay
webhook verification (`internal/payments/razorpay.go`) both use constant-time
HMAC comparison.

## What's stubbed vs. real

- **Razorpay checkout**: the webhook *receiver* (`internal/payments`,
  `cmd/api`'s `/api/payments/razorpay/webhook`) is real and verifies
  signatures correctly. Actually *creating* a Razorpay order/checkout
  session (which needs `RAZORPAY_KEY_ID`/`RAZORPAY_KEY_SECRET` and a live
  account) is not wired up — `web/app/page.tsx`'s "Fund this batch" button
  says so explicitly rather than pretending to charge anyone.
- **Admin auth**: `/api/admin/batches/dispatch` is gated by a single shared
  bearer token (`ADMIN_API_TOKEN`). Fine for a small trusted organizer
  group; replace with real per-admin accounts before wider rollout.
- **Fulfillment (Phase 4 step 2)**: placing the actual order via
  Swiggy/Zomato's "Group Order" feature is a manual, human step by design —
  there is no unauthorized API integration with either platform in this
  codebase, matching the plan's explicit intent to avoid that.

## Local development

Requires Go 1.24+, Node 20+, Docker.

```bash
cp .env.example .env        # fill in WhatsApp/Razorpay creds as you get them;
                             # generate PHONE_ENCRYPTION_KEY with: openssl rand -base64 32
make infra-up                # postgres, redis, kafka
export $(grep -v '^#' .env | xargs)
make migrate DATABASE_URL="$DATABASE_URL"

make run-webhook             # terminal 1
make run-worker               # terminal 2
make run-aggregator           # terminal 3
make run-api                  # terminal 4

cd web && cp .env.local.example .env.local && npm install && npm run dev
```

Point Meta's webhook subscription at `https://<your-host>/webhook` and set
`WHATSAPP_VERIFY_TOKEN` to whatever you configure in the Meta app dashboard.

## Testing

`go build ./...`, `go vet ./...`, and `go test ./...` are clean.
`internal/hashutil` has round-trip/normalization tests for the
hash+encrypt phone handling described above. The highest-value next
addition would be `internal/bot` flow tests against a fake
store/session/WA client to lock in the conversation state machine.
