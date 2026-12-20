-- +goose Up
-- Audit log of staff actions on events. APPEND-ONLY, like application_reviews.
CREATE TABLE event_reviews (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    event_id     uuid NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    action       text NOT NULL CHECK (action IN ('approve', 'request_changes', 'reject',
                                                 'publish', 'unpublish', 'feature', 'unfeature')),
    from_status  text NOT NULL,
    to_status    text NOT NULL,
    note         text,
    reviewer     text NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX event_reviews_event_idx ON event_reviews (event_id, id);

-- Reuses the function created with application_reviews.
CREATE TRIGGER event_reviews_append_only
    BEFORE UPDATE OR DELETE ON event_reviews
    FOR EACH ROW EXECUTE FUNCTION forbid_audit_change();

-- The staff lists: "events with this status, soonest first".
CREATE INDEX events_staff_idx ON events (status, starts_at, id);

-- +goose Down
DROP INDEX events_staff_idx;
DROP TABLE event_reviews;