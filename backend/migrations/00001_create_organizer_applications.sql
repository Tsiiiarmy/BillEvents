-- +goose Up
-- One row per organizer application (the onboarding form).
CREATE TABLE organizer_applications (
    id                 uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    ref                text NOT NULL UNIQUE,                 -- human-friendly, e.g. APP-7KQ2MX
    status             text NOT NULL DEFAULT 'pending'
                       CHECK (status IN ('pending', 'changes_required', 'rejected', 'approved')),

    -- 01 Your events
    event_kinds        text[] NOT NULL CHECK (cardinality(event_kinds) > 0),
    other_kind         text,
    event_size         text NOT NULL,                        -- checked in Go (config list)

    -- 02 Identity (verified by Fayda; we keep only what we need)
    email              text NOT NULL,
    fayda_sub          text NOT NULL,                        -- Fayda's stable ID for this person
    full_name          text NOT NULL,
    phone              text NOT NULL,
    date_of_birth      date,
    id_last4           text NOT NULL CHECK (id_last4 ~ '^[0-9]{4}$'),
    fayda_verified_at  timestamptz NOT NULL,

    -- 03 Organizer
    organizer_type     text NOT NULL,                        -- checked in Go (config list)
    org_name           text,
    merchant_id        text,
    city               text NOT NULL,
    answers            jsonb NOT NULL DEFAULT '{}',          -- yes/no answers, e.g. {"vat": true}

    -- 04 Agreement
    agreed_accurate_at timestamptz NOT NULL,

    -- Review (filled in by Compliance in the back office)
    review_note        text,
    reviewed_at        timestamptz,

    submitted_at       timestamptz NOT NULL DEFAULT now(),
    updated_at         timestamptz NOT NULL DEFAULT now(),

    -- Business rule: "changes required" and "rejected" must always say why.
    CONSTRAINT review_note_required CHECK (
        status NOT IN ('changes_required', 'rejected') OR review_note IS NOT NULL
    )
);

-- The back office queue: "pending applications, oldest first".
CREATE INDEX organizer_applications_queue_idx
    ON organizer_applications (status, submitted_at);

-- +goose Down
DROP TABLE organizer_applications;