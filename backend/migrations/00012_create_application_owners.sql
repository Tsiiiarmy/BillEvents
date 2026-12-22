-- +goose Up
-- Which account an application belongs to. A separate table, like event_owners,
-- so applications made before accounts existed simply have no owner.
CREATE TABLE application_owners (
    application_id  uuid PRIMARY KEY REFERENCES organizer_applications (id) ON DELETE RESTRICT,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    created_at      timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX application_owners_user_idx ON application_owners (user_id);

-- A resubmission moves an application back to 'pending'. Let the audit trail record that.
ALTER TABLE application_reviews DROP CONSTRAINT application_reviews_to_status_check;
ALTER TABLE application_reviews ADD CONSTRAINT application_reviews_to_status_check
    CHECK (to_status IN ('pending', 'changes_required', 'rejected', 'approved'));

-- +goose Down
-- The wider status list stays: audit lines that say 'pending' cannot be removed.
DROP TABLE application_owners;