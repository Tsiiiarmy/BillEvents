-- +goose Up
ALTER TABLE users ADD COLUMN last_sign_in_at timestamptz;

-- One row each time a session starts: who, and when.
CREATE TABLE sign_ins (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX sign_ins_time_idx ON sign_ins (created_at);

-- The staff list shows newest accounts first.
CREATE INDEX users_newest_idx ON users (created_at DESC, id DESC);

-- +goose Down
DROP INDEX users_newest_idx;
DROP TABLE sign_ins;
ALTER TABLE users DROP COLUMN last_sign_in_at;