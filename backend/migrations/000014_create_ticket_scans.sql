-- +goose Up
-- The door's logbook: every admission, every refused second try, every undo.
CREATE TABLE ticket_scans (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ticket_id   uuid NOT NULL REFERENCES tickets (id) ON DELETE RESTRICT,
    event_id    uuid NOT NULL REFERENCES events (id) ON DELETE RESTRICT,
    scanned_by  uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    result      text NOT NULL CHECK (result IN ('admitted', 'already_used', 'undone')),
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX ticket_scans_ticket_idx ON ticket_scans (ticket_id, created_at);

-- History is never edited or deleted, same as the other audit tables.
CREATE TRIGGER ticket_scans_append_only
    BEFORE UPDATE OR DELETE ON ticket_scans
    FOR EACH ROW EXECUTE FUNCTION forbid_audit_change();

-- +goose Down
DROP TABLE ticket_scans;