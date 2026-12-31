-- +goose Up
-- Messages waiting to be sent. The text is erased once a message is sent or given up.
CREATE TABLE outbox (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    channel     text        NOT NULL CHECK (channel IN ('email', 'sms')),
    recipient   text        NOT NULL,
    subject     text        NOT NULL DEFAULT '',
    body        text,
    kind        text        NOT NULL,           -- 'order_paid', 'password_reset', ...
    dedupe_key  text        UNIQUE,             -- the same news is never queued twice
    status      text        NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'sent', 'failed')),
    attempts    integer     NOT NULL DEFAULT 0,
    last_error  text,
    next_try_at timestamptz NOT NULL DEFAULT now(),
    give_up_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    sent_at     timestamptz
);
CREATE INDEX outbox_due_idx ON outbox (next_try_at) WHERE status = 'waiting';

CREATE TABLE password_resets (
    token_hash bytea PRIMARY KEY,               -- the fingerprint, never the link itself
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX password_resets_user_idx ON password_resets (user_id, created_at);

-- +goose Down
DROP TABLE password_resets;
DROP TABLE outbox;