-- Core schema for the WhatsApp food aggregation platform.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE users (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone_hash       TEXT NOT NULL UNIQUE, -- HMAC-SHA256(phone, salt); used for lookup/dedup only
    phone_encrypted  TEXT NOT NULL,        -- AES-GCM ciphertext; decrypted only to send WhatsApp messages
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_order_time  TIMESTAMPTZ,
    is_blocked       BOOLEAN NOT NULL DEFAULT false
);

CREATE TABLE restaurants (
    id     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name   TEXT NOT NULL,
    active BOOLEAN NOT NULL DEFAULT true
);

CREATE TABLE menu_items (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    price_inr     INTEGER NOT NULL CHECK (price_inr > 0)
);

CREATE TABLE batches (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    restaurant_id     UUID NOT NULL REFERENCES restaurants(id),
    total_cost_inr    INTEGER NOT NULL DEFAULT 0,
    funding_status    TEXT NOT NULL DEFAULT 'open'
                      CHECK (funding_status IN ('open', 'funding', 'funded', 'dispatched', 'delivered')),
    payment_ref       TEXT,
    assigned_admin_id UUID,
    delivery_point    TEXT NOT NULL DEFAULT '',
    eta_minutes       INTEGER,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE orders (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID NOT NULL REFERENCES users(id),
    restaurant_id UUID NOT NULL REFERENCES restaurants(id),
    item_details  TEXT NOT NULL,
    price_inr     INTEGER NOT NULL, -- snapshot of the menu item price at order time
    status        TEXT NOT NULL DEFAULT 'pending'
                  CHECK (status IN ('pending', 'funded', 'delivered', 'cancelled')),
    batch_id      UUID REFERENCES batches(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_orders_status_restaurant ON orders (status, restaurant_id);
CREATE INDEX idx_orders_batch_id ON orders (batch_id);
CREATE INDEX idx_batches_funding_status ON batches (funding_status);
CREATE INDEX idx_users_phone_hash ON users (phone_hash);
