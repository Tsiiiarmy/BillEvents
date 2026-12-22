-- +goose Up
CREATE TABLE users (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name           text NOT NULL,
    email          text NOT NULL UNIQUE CHECK (email = lower(email)),          -- always stored lowercase
    phone          text NOT NULL UNIQUE CHECK (phone ~ '^\+251[79][0-9]{8}$'), -- always +251…
    password_hash  text NOT NULL,                                              -- bcrypt; never the password
    role           text NOT NULL DEFAULT 'customer'
                   CHECK (role IN ('customer', 'owner', 'admin', 'compliance', 'events', 'finance', 'support', 'auditor')),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now()
);

-- One row per signed-in browser. Deleting the row signs that browser out at once.
CREATE TABLE sessions (
    token_hash  bytea PRIMARY KEY,   -- the fingerprint of the session ticket, never the ticket
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL
);
CREATE INDEX sessions_user_idx ON sessions (user_id);

-- +goose Down
DROP TABLE sessions;
DROP TABLE users;