-- +goose Up
-- How many of each tier are taken (held in a checkout, or sold).
ALTER TABLE ticket_tiers ADD COLUMN reserved integer NOT NULL DEFAULT 0 CHECK (reserved >= 0);
-- The last line of defence: the database itself refuses to oversell.
ALTER TABLE ticket_tiers ADD CONSTRAINT ticket_tiers_never_oversold CHECK (reserved <= quantity);

CREATE TABLE orders (
    id               uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ref              text NOT NULL UNIQUE,                      -- human-friendly, e.g. BE-7KQ2MX
    user_id          uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    event_id         uuid NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    status           text NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'paid', 'failed', 'cancelled', 'expired')),
    subtotal_santim  bigint NOT NULL CHECK (subtotal_santim >= 0),
    fee_santim       bigint NOT NULL CHECK (fee_santim >= 0),   -- always its own line, never folded in
    total_santim     bigint NOT NULL CHECK (total_santim = subtotal_santim + fee_santim),
    contact_name     text NOT NULL,
    contact_email    text NOT NULL,
    contact_phone    text NOT NULL,
    idempotency_key  text NOT NULL,
    payment_method   text,
    expires_at       timestamptz NOT NULL,                      -- the 30-minute hold
    paid_at          timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    -- The same key from the same account can only ever mean ONE order.
    UNIQUE (user_id, idempotency_key)
);
CREATE INDEX orders_user_idx ON orders (user_id, created_at DESC);
-- The sweeper only looks at unpaid orders: a small partial index.
CREATE INDEX orders_expiry_idx ON orders (expires_at) WHERE status = 'pending';

CREATE TABLE order_items (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id           uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    tier_id            uuid NOT NULL REFERENCES ticket_tiers (id) ON DELETE RESTRICT,
    tier_name          text NOT NULL,                           -- copied: a receipt must not change later
    unit_price_santim  bigint NOT NULL CHECK (unit_price_santim >= 0),
    quantity           integer NOT NULL CHECK (quantity BETWEEN 1 AND 6),
    UNIQUE (order_id, tier_id)
);

CREATE TABLE tickets (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    order_id    uuid NOT NULL REFERENCES orders (id) ON DELETE RESTRICT,
    tier_id     uuid NOT NULL REFERENCES ticket_tiers (id) ON DELETE RESTRICT,
    code        text NOT NULL UNIQUE,                           -- e.g. 4JTN-9QKD-2MR7
    status      text NOT NULL DEFAULT 'valid' CHECK (status IN ('valid', 'used', 'void')),
    used_at     timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX tickets_order_idx ON tickets (order_id);

-- +goose Down
DROP TABLE tickets;
DROP TABLE order_items;
DROP TABLE orders;
ALTER TABLE ticket_tiers DROP CONSTRAINT ticket_tiers_never_oversold;
ALTER TABLE ticket_tiers DROP COLUMN reserved;