-- +goose Up
CREATE TABLE events (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    slug         text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    title        text NOT NULL,
    category     text NOT NULL,                 -- an id like 'music'; the list is checked in Go
    description  text NOT NULL DEFAULT '',
    venue        text NOT NULL,
    city         text NOT NULL,
    starts_at    timestamptz NOT NULL,
    image_key    text,                          -- which picture; the file itself lives elsewhere
    featured     boolean NOT NULL DEFAULT false,
    status       text NOT NULL DEFAULT 'draft'
                 CHECK (status IN ('draft', 'pending_review', 'changes_required', 'rejected',
                                   'approved', 'published', 'sold_out', 'ended')),
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

-- Customers only see published and sold-out events, soonest first.
-- A PARTIAL index: it holds only those rows.
CREATE INDEX events_public_idx ON events (starts_at, id)
    WHERE status IN ('published', 'sold_out');

CREATE TABLE ticket_tiers (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id      uuid NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    code          text NOT NULL,                -- 'early', 'regular', 'vip'
    name          text NOT NULL,
    price_santim  bigint NOT NULL CHECK (price_santim >= 0),   -- money as whole santim, never decimals
    note          text NOT NULL DEFAULT '',
    sort_order    int NOT NULL DEFAULT 0,
    UNIQUE (event_id, code)
);

-- +goose Down
DROP TABLE ticket_tiers;
DROP TABLE events;