-- +goose Up
-- Audit log of review decisions. APPEND-ONLY: rows can be added, never changed or deleted.
CREATE TABLE application_reviews (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    application_id  uuid NOT NULL REFERENCES organizer_applications (id) ON DELETE RESTRICT,
    from_status     text NOT NULL,
    to_status       text NOT NULL CHECK (to_status IN ('changes_required', 'rejected', 'approved')),
    note            text,
    reviewer        text NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now()
);

-- "Show the history of application X" is fast.
CREATE INDEX application_reviews_app_idx ON application_reviews (application_id, created_at);

-- Cursor pagination sorts by (submitted_at, id), so the queue index includes id too.
CREATE INDEX organizer_applications_queue2_idx ON organizer_applications (status, submitted_at, id);
DROP INDEX organizer_applications_queue_idx;

-- +goose StatementBegin
CREATE FUNCTION forbid_audit_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit log is append-only';
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER application_reviews_append_only
    BEFORE UPDATE OR DELETE ON application_reviews
    FOR EACH ROW EXECUTE FUNCTION forbid_audit_change();

-- +goose Down
DROP TABLE application_reviews;
DROP FUNCTION forbid_audit_change();
CREATE INDEX organizer_applications_queue_idx ON organizer_applications (status, submitted_at);
DROP INDEX organizer_applications_queue2_idx;