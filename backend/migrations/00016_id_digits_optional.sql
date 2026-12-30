-- +goose Up
ALTER TABLE organizer_applications DROP CONSTRAINT organizer_applications_id_last4_check;
ALTER TABLE organizer_applications ALTER COLUMN id_last4 SET DEFAULT '';
ALTER TABLE organizer_applications ADD CONSTRAINT organizer_applications_id_last4_check
    CHECK (id_last4 ~ '^([0-9]{4})?$');

-- +goose Down
ALTER TABLE organizer_applications DROP CONSTRAINT organizer_applications_id_last4_check;
ALTER TABLE organizer_applications ALTER COLUMN id_last4 DROP DEFAULT;
ALTER TABLE organizer_applications ADD CONSTRAINT organizer_applications_id_last4_check
    CHECK (id_last4 ~ '^[0-9]{4}$') NOT VALID;