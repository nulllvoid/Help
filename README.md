# WhatsApp Food Aggregation Platform

A WhatsApp-based food ordering bot for high-density gathering points (e.g.
Jantar Mantar), aggregating individual requests into batches that external
supporters can fund, then bridging the funded batch to real delivery via a
human organizer's own Swiggy/Zomato "Group Order" feature.

This repo implements the architecture from the technical execution plan in
four phases. **All four phases are code-complete**, including real Razorpay
order creation + Checkout, per-admin login, and an admin dashboard UI. What's
left is entirely external: live credentials and hosting only you can provide
(see "What you still need to supply" below) — nothing further to build in
this repo to go from MVP to a real deployment.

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
| `api`         | Public `GET /api/batches/open` + `POST /api/payments/order` (creates a real Razorpay order) for the supporter dashboard; Razorpay webhook (`POST /api/payments/razorpay/webhook`, HMAC-verified) that marks a batch funded; `POST /api/admin/login` (per-admin accounts); admin-only `GET /api/admin/batches/funded` and `POST /api/admin/batches/dispatch` that records delivery details and broadcasts a WhatsApp notification to everyone in the batch. |
| `admin-seed`  | One-off CLI (`go run ./cmd/admin-seed -username=...`) that creates an admin account. There is no self-signup by design. |

### Web (`web/`)

Two pages, both Next.js App Router client components:

- `/` — public supporter dashboard. Lists open batches and funds them via
  real Razorpay Checkout (`web/lib/razorpay.ts` loads `checkout.js` and opens
  it against an order created by `POST /api/payments/order`). The batch is
  only marked funded once the signed webhook confirms payment — the
  checkout success callback just shows a "thank you" message.
- `/admin` — organizer dashboard. Login form backed by `/api/admin/login`
  (token kept in `sessionStorage`, not `localStorage`, so it doesn't outlive
  the tab); lists funded batches; a delivery-point + ETA form dispatches a
  batch and broadcasts the WhatsApp notification.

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

- **Razorpay**: both sides are real — `internal/payments/razorpay_client.go`
  creates a live order via the Orders API, `web/app/page.tsx` opens actual
  Razorpay Checkout against it, and the webhook handler verifies the
  signature before marking a batch funded. It only *works* once you supply
  a live `RAZORPAY_KEY_ID`/`RAZORPAY_KEY_SECRET`/`RAZORPAY_WEBHOOK_SECRET` —
  see below.
- **Admin auth**: real per-admin accounts (bcrypt password hashes, HMAC-signed
  session tokens, `internal/auth`), created via `cmd/admin-seed`. No shared
  secret anymore.
- **Fulfillment (Phase 4 step 2)**: placing the actual order via
  Swiggy/Zomato's "Group Order" feature is a manual, human step by design —
  there is no unauthorized API integration with either platform in this
  codebase, matching the plan's explicit intent to avoid that.

## What you still need to supply

Nothing left to code, but the system does nothing without these, and none of
them are things this repo can obtain on your behalf:

1. **A WhatsApp Business Cloud API app** (Meta for Developers) — phone
   number ID, permanent access token, app secret, and a verify token you
   choose yourself.
2. **A public HTTPS URL** for `cmd/webhook` — Meta will not deliver webhooks
   to `localhost`.
3. **A Razorpay account** (KYC required for a live account) — key ID, key
   secret, and a webhook secret configured on a webhook pointed at
   `POST /api/payments/razorpay/webhook` subscribed to `payment.captured`.
4. **Hosting** for the four Go services + Postgres + Redis + Kafka + the
   Next.js app — `docker-compose.yml` covers local dev only.
5. **At least one admin account** — run `go run ./cmd/admin-seed
   -username=<name>` against the deployed database.
6. **Real restaurant/menu data** — `migrations/0002_seed_restaurants.up.sql`
   is placeholder data for local development only.

## Local development

Requires Go 1.24+, Node 20+, Docker.

```bash
cp .env.example .env        # fill in WhatsApp/Razorpay creds as you get them;
                             # generate PHONE_ENCRYPTION_KEY and ADMIN_JWT_SECRET with: openssl rand -base64 32
make infra-up                # postgres, redis, kafka
export $(grep -v '^#' .env | xargs)
make migrate DATABASE_URL="$DATABASE_URL"

go run ./cmd/admin-seed -username=you   # create your first admin login, prompts for a password

make run-webhook             # terminal 1
make run-worker               # terminal 2
make run-aggregator           # terminal 3
make run-api                  # terminal 4

cd web && cp .env.local.example .env.local && npm install && npm run dev
# supporter dashboard: http://localhost:3000
# organizer dashboard: http://localhost:3000/admin
```

Point Meta's webhook subscription at `https://<your-host>/webhook` and set
`WHATSAPP_VERIFY_TOKEN` to whatever you configure in the Meta app dashboard.
Point a Razorpay webhook (event: `payment.captured`) at
`https://<your-host>/api/payments/razorpay/webhook`.

## Testing

`go build ./...`, `go vet ./...`, and `go test ./...` are clean; `next build`
is clean for both dashboard pages. Test coverage:

- `internal/hashutil` — round-trip/normalization tests for the hash+encrypt
  phone handling.
- `internal/auth` — token round-trip, wrong-secret rejection, expiry
  rejection, and password hash/check.
- `internal/bot` — the full conversation state machine (trigger, rate-limit
  rejection, menu selection, confirm, cancel) against fakes for the
  store/session/rate-limiter/WhatsApp-sender interfaces it depends on.
