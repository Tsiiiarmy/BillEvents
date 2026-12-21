-- +goose Up
-- Who an event belongs to. Today: the approved application. Later: an organizer account.
-- A separate table, so events seeded for demos simply have no owner.
CREATE TABLE event_owners (
    event_id        uuid PRIMARY KEY REFERENCES events (id) ON DELETE RESTRICT,
    application_id  uuid NOT NULL REFERENCES organizer_applications (id) ON DELETE RESTRICT,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX event_owners_application_idx ON event_owners (application_id);

-- Organizers can now act too: allow 'submit' in the event history.
ALTER TABLE event_reviews DROP CONSTRAINT event_reviews_action_check;
ALTER TABLE event_reviews ADD CONSTRAINT event_reviews_action_check
    CHECK (action IN ('submit', 'approve', 'request_changes', 'reject',
                      'publish', 'unpublish', 'feature', 'unfeature'));

-- +goose Down
-- The wider action list stays: history lines that say 'submit' cannot be removed.
DROP TABLE event_owners;