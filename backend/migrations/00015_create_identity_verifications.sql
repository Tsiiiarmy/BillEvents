-- +goose Up
-- One row per account: who Fayda says this person is. Written only by the server,
-- only after Fayda confirmed it. Verifying again replaces the row.
CREATE TABLE IF NOT EXISTS identity_verifications (
    user_id     uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    fayda_sub   text        NOT NULL,
    full_name   text        NOT NULL,
    birthdate   date,
    phone       text,
    verified_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS identity_verifications_sub_idx ON identity_verifications (fayda_sub);

-- +goose Down
DROP TABLE identity_verifications;