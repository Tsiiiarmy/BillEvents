-- +goose Up
-- The DETAILS of uploaded documents. The files themselves live in secure file
-- storage (later stage); storage_key says where.
CREATE TABLE application_documents (
    id              uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    application_id  uuid NOT NULL
                    REFERENCES organizer_applications (id) ON DELETE RESTRICT,
    doc_type        text NOT NULL,                           -- e.g. 'bank', 'license', 'agreement'
    file_name       text NOT NULL,
    content_type    text NOT NULL
                    CHECK (content_type IN ('application/pdf', 'image/jpeg', 'image/png')),
    size_bytes      bigint NOT NULL CHECK (size_bytes > 0 AND size_bytes <= 5242880), -- max 5 MB
    storage_key     text NOT NULL UNIQUE,
    uploaded_at     timestamptz NOT NULL DEFAULT now(),

    -- One document of each type per application (a re-upload replaces it).
    UNIQUE (application_id, doc_type)
);

-- +goose Down
DROP TABLE application_documents;