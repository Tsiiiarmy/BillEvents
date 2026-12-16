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