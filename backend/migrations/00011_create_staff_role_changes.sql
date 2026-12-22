-- +goose Up
-- Who gave which role to whom, and when. APPEND-ONLY, like the other audit tables.
CREATE TABLE staff_role_changes (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE RESTRICT,
    from_role   text NOT NULL,
    to_role     text NOT NULL,
    changed_by  text NOT NULL,   -- "Name <email>" of the Owner, or "terminal"
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TRIGGER staff_role_changes_append_only
    BEFORE UPDATE OR DELETE ON staff_role_changes
    FOR EACH ROW EXECUTE FUNCTION forbid_audit_change();

-- +goose Down
DROP TABLE staff_role_changes;