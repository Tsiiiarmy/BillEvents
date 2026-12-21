-- +goose Up
-- The fingerprint (SHA-256) of the secret an applicant must present to upload documents.
-- Only the fingerprint is stored: a leaked database reveals no usable tokens.
ALTER TABLE organizer_applications ADD COLUMN upload_token_hash bytea;

-- +goose Down
ALTER TABLE organizer_applications DROP COLUMN upload_token_hash;