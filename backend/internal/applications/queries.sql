-- name: CreateApplication :one
INSERT INTO organizer_applications (
    ref, event_kinds, other_kind, event_size, email, fayda_sub, full_name, phone,
    date_of_birth, id_last4, fayda_verified_at, organizer_type, org_name, merchant_id,
    city, answers, agreed_accurate_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17
)
RETURNING *;

-- name: GetApplicationByRef :one
SELECT * FROM organizer_applications
WHERE ref = $1;

-- name: ListPendingApplications :many
SELECT ref, full_name, organizer_type, org_name, submitted_at
FROM organizer_applications
WHERE status = 'pending'
ORDER BY submitted_at
LIMIT $1;

-- name: ListApplicationQueue :many
-- Cursor pagination: the next page starts AFTER the bookmark (after_time, after_id).
SELECT id, ref, full_name, organizer_type, org_name, city, submitted_at
FROM organizer_applications
WHERE status = sqlc.arg(status)
  AND (submitted_at, id) > (sqlc.arg(after_time)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY submitted_at, id
LIMIT sqlc.arg(max_rows);

-- name: DecideApplication :one
-- Compare-and-set: only changes the row if it is STILL pending.
UPDATE organizer_applications
SET status      = sqlc.arg(to_status),
    review_note = sqlc.narg(review_note),
    reviewed_at = now(),
    updated_at  = now()
WHERE ref = sqlc.arg(ref) AND status = 'pending'
RETURNING *;

-- name: InsertApplicationReview :exec
INSERT INTO application_reviews (application_id, from_status, to_status, note, reviewer)
VALUES ($1, $2, $3, $4, $5);

-- name: CountApplicationsByStatus :many
SELECT status, count(*) AS total
FROM organizer_applications
GROUP BY status;

-- name: ListReviews :many
-- The audit trail, newest first. ref is optional: NULL means every application.
SELECT r.id, a.ref, r.from_status, r.to_status, r.note, r.reviewer, r.created_at
FROM application_reviews r
JOIN organizer_applications a ON a.id = r.application_id
WHERE r.id < sqlc.arg(before_id)
  AND (sqlc.narg(ref)::text IS NULL OR a.ref = sqlc.narg(ref)::text)
ORDER BY r.id DESC
LIMIT sqlc.arg(max_rows);

-- name: SetUploadTokenHash :exec
UPDATE organizer_applications SET upload_token_hash = $2 WHERE id = $1;

-- name: GetApplicationForUpload :one
-- FOR UPDATE: two uploads of the same document type can't trip over each other.
SELECT id, status, upload_token_hash
FROM organizer_applications
WHERE ref = $1
FOR UPDATE;

-- name: DeleteApplicationDocument :one
DELETE FROM application_documents
WHERE application_id = $1 AND doc_type = $2
RETURNING storage_key;

-- name: InsertApplicationDocument :one
INSERT INTO application_documents (application_id, doc_type, file_name, content_type, size_bytes, storage_key)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, doc_type, file_name, content_type, size_bytes, uploaded_at;

-- name: ListApplicationDocuments :many
SELECT d.id, d.doc_type, d.file_name, d.content_type, d.size_bytes, d.uploaded_at
FROM application_documents d
JOIN organizer_applications a ON a.id = d.application_id
WHERE a.ref = $1
ORDER BY d.uploaded_at;

-- name: GetApplicationDocument :one
-- The ref is part of the question, so a document id from another application finds nothing.
SELECT d.storage_key, d.file_name, d.content_type
FROM application_documents d
JOIN organizer_applications a ON a.id = d.application_id
WHERE a.ref = sqlc.arg(ref) AND d.id = sqlc.arg(id);

-- name: LockUserRow :one
-- Makes two submissions from the SAME account wait for each other.
SELECT id FROM users WHERE id = $1 FOR UPDATE;

-- name: SetApplicationOwner :exec
INSERT INTO application_owners (application_id, user_id) VALUES ($1, $2);

-- name: GetLatestApplicationForUser :one
SELECT * FROM organizer_applications
WHERE id IN (SELECT application_id FROM application_owners WHERE user_id = $1)
ORDER BY submitted_at DESC, id DESC
LIMIT 1;

-- name: ResubmitApplication :one
-- Compare-and-set: only an application that is waiting for changes can be resubmitted.
-- The identity columns are not touched: those come from Fayda, not from the form.
UPDATE organizer_applications
SET event_kinds = sqlc.arg(event_kinds), other_kind = sqlc.narg(other_kind), event_size = sqlc.arg(event_size),
    email = sqlc.arg(email), phone = sqlc.arg(phone),
    organizer_type = sqlc.arg(organizer_type), org_name = sqlc.narg(org_name), merchant_id = sqlc.narg(merchant_id),
    city = sqlc.arg(city), answers = sqlc.arg(answers), agreed_accurate_at = sqlc.arg(agreed_accurate_at),
    status = 'pending', review_note = NULL, reviewed_at = NULL, updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'changes_required'
RETURNING *;

-- name: GetOwnedApplicationForUpload :one
-- "…and it is mine": the ownership check is part of the question.
SELECT id, status FROM organizer_applications
WHERE ref = sqlc.arg(ref)
  AND id IN (SELECT application_id FROM application_owners WHERE user_id = sqlc.arg(user_id))
FOR UPDATE;