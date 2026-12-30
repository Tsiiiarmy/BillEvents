-- +goose Up
ALTER TABLE organizer_applications DROP COLUMN upload_token_hash;

-- +goose Down
ALTER TABLE organizer_applications ADD COLUMN upload_token_hash bytea;
