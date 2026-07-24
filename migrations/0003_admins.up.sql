-- Per-admin accounts, replacing a single shared bearer token. Accounts are
-- created out-of-band via `cmd/admin-seed` (invite-only, no self-signup).

CREATE TABLE admins (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username      TEXT NOT NULL UNIQUE,
    password_hash TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE batches
    ADD CONSTRAINT fk_batches_assigned_admin
    FOREIGN KEY (assigned_admin_id) REFERENCES admins(id);
