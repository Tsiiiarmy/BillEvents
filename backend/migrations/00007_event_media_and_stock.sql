-- +goose Up
ALTER TABLE events ADD COLUMN ends_at timestamptz;
ALTER TABLE events ADD COLUMN min_age integer NOT NULL DEFAULT 0 CHECK (min_age IN (0, 18, 21));
ALTER TABLE events ADD COLUMN video_link text;
ALTER TABLE events ADD CONSTRAINT events_ends_after_start CHECK (ends_at IS NULL OR ends_at > starts_at);

-- How many of each ticket type exist. Never sent to the public.
ALTER TABLE ticket_tiers ADD COLUMN quantity integer NOT NULL DEFAULT 100
    CHECK (quantity BETWEEN 1 AND 100000);

-- The DETAILS of each photo. The file itself lives in file storage; storage_key says where.
CREATE TABLE event_images (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    event_id      uuid NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    storage_key   text NOT NULL UNIQUE,
    content_type  text NOT NULL CHECK (content_type IN ('image/jpeg', 'image/png')),
    size_bytes    bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 5242880),
    width         integer NOT NULL,
    height        integer NOT NULL,
    sort_order    integer NOT NULL DEFAULT 0,   -- 0 is the cover
    created_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX event_images_event_idx ON event_images (event_id, sort_order, created_at);

-- +goose Down
DROP TABLE event_images;
ALTER TABLE ticket_tiers DROP COLUMN quantity;
ALTER TABLE events DROP CONSTRAINT events_ends_after_start;
ALTER TABLE events DROP COLUMN video_link;
ALTER TABLE events DROP COLUMN min_age;
ALTER TABLE events DROP COLUMN ends_at;

