-- name: ListPublicEvents :many
-- One query gives the page, each event's lowest price AND its cover photo (no N+1).
-- Every filter is optional: NULL means "don't filter by this".
SELECT e.id, e.slug, e.title, e.category, e.venue, e.city, e.starts_at, e.image_key,
       e.featured, e.status,
       COALESCE((SELECT min(t.price_santim) FROM ticket_tiers t WHERE t.event_id = e.id), 0)::bigint AS price_from_santim,
       COALESCE((SELECT i.storage_key FROM event_images i WHERE i.event_id = e.id
                 ORDER BY i.sort_order, i.created_at LIMIT 1), '')::text AS cover_key
FROM events e
WHERE e.status IN ('published', 'sold_out')
  AND e.starts_at >= sqlc.arg(from_time)::timestamptz
  AND (e.starts_at, e.id) > (sqlc.arg(after_time)::timestamptz, sqlc.arg(after_id)::uuid)
  AND (sqlc.narg(category)::text IS NULL OR e.category = sqlc.narg(category)::text)
  AND (sqlc.narg(city)::text IS NULL OR e.city = sqlc.narg(city)::text)
  AND (sqlc.narg(featured)::boolean IS NULL OR e.featured = sqlc.narg(featured)::boolean)
  AND (sqlc.narg(search)::text IS NULL OR e.title ILIKE '%' || sqlc.narg(search)::text || '%')
ORDER BY e.starts_at, e.id
LIMIT sqlc.arg(max_rows);

-- name: GetPublicEventBySlug :one
SELECT * FROM events
WHERE slug = $1 AND status IN ('published', 'sold_out');

-- name: ListTicketTiers :many
-- PUBLIC: never the quantity, only whether any are left right now.
SELECT code, name, price_santim, note, (reserved >= quantity)::boolean AS sold_out
FROM ticket_tiers
WHERE event_id = $1
ORDER BY sort_order, price_santim;

-- name: ListTicketTiersFull :many
-- For organizers and staff ONLY: includes the quantity. The public query above does not.
SELECT code, name, price_santim, note, quantity
FROM ticket_tiers
WHERE event_id = $1
ORDER BY sort_order, price_santim;

-- name: ListStaffEvents :many
SELECT id, slug, title, category, venue, city, starts_at, status, featured
FROM events
WHERE status = sqlc.arg(status)
  AND (starts_at, id) > (sqlc.arg(after_time)::timestamptz, sqlc.arg(after_id)::uuid)
ORDER BY starts_at, id
LIMIT sqlc.arg(max_rows);

-- name: CountEventsByStatus :many
SELECT status, count(*) AS total
FROM events
GROUP BY status;

-- name: GetEventBySlug :one
SELECT * FROM events WHERE slug = $1;

-- name: GetEventForUpdate :one
-- FOR UPDATE locks this row until the transaction ends.
SELECT * FROM events WHERE slug = $1 FOR UPDATE;

-- name: SetEventStatus :one
UPDATE events SET status = sqlc.arg(status), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetEventFeatured :one
UPDATE events SET featured = sqlc.arg(featured), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: InsertEventReview :exec
INSERT INTO event_reviews (event_id, action, from_status, to_status, note, reviewer)
VALUES (sqlc.arg(event_id), sqlc.arg(action), sqlc.arg(from_status), sqlc.arg(to_status), sqlc.narg(note), sqlc.arg(reviewer));

-- name: ListEventReviews :many
SELECT id, action, from_status, to_status, note, reviewer, created_at
FROM event_reviews
WHERE event_id = $1
ORDER BY id DESC
LIMIT 50;

-- name: CreateEvent :one
-- No status here: every new event starts as 'draft' (the column default).
INSERT INTO events (slug, title, category, description, venue, city, starts_at, ends_at, min_age, video_link)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: SetEventOwner :exec
INSERT INTO event_owners (event_id, application_id) VALUES ($1, $2);

-- name: InsertTicketTier :exec
INSERT INTO ticket_tiers (event_id, code, name, price_santim, note, sort_order, quantity)
VALUES ($1, $2, $3, $4, $5, $6, $7);

-- name: DeleteTicketTiers :exec
DELETE FROM ticket_tiers WHERE event_id = $1;

-- name: UpdateEventDetails :one
UPDATE events
SET title = sqlc.arg(title), category = sqlc.arg(category), description = sqlc.arg(description),
    venue = sqlc.arg(venue), city = sqlc.arg(city), starts_at = sqlc.arg(starts_at),
    ends_at = sqlc.narg(ends_at), min_age = sqlc.arg(min_age), video_link = sqlc.narg(video_link),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ListOwnedEvents :many
SELECT e.id, e.slug, e.title, e.category, e.venue, e.city, e.starts_at, e.status, e.featured, e.updated_at,
       COALESCE((SELECT i.storage_key FROM event_images i WHERE i.event_id = e.id
                 ORDER BY i.sort_order, i.created_at LIMIT 1), '')::text AS cover_key
FROM events e
JOIN event_owners o ON o.event_id = e.id
WHERE o.application_id = $1
ORDER BY e.created_at DESC
LIMIT 100;

-- name: GetOwnedEvent :one
-- "...and it is mine": the ownership check is part of the question itself.
SELECT * FROM events
WHERE slug = sqlc.arg(slug)
  AND id IN (SELECT event_id FROM event_owners WHERE application_id = sqlc.arg(application_id));

-- name: GetOwnedEventForUpdate :one
SELECT * FROM events
WHERE slug = sqlc.arg(slug)
  AND id IN (SELECT event_id FROM event_owners WHERE application_id = sqlc.arg(application_id))
FOR UPDATE;

-- name: ListEventImages :many
SELECT id, storage_key, width, height
FROM event_images
WHERE event_id = $1
ORDER BY sort_order, created_at;

-- name: CountEventImages :one
SELECT count(*) FROM event_images WHERE event_id = $1;

-- name: InsertEventImage :one
INSERT INTO event_images (event_id, storage_key, content_type, size_bytes, width, height, sort_order)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING id, storage_key;

-- name: DeleteEventImage :one
DELETE FROM event_images WHERE id = $1 AND event_id = $2
RETURNING storage_key;


-- name: ListAllEventReviews :many
-- The audit trail across ALL events, newest first. before_id = 0 means "start from the newest".
SELECT r.id, r.action, r.from_status, r.to_status, r.note, r.reviewer, r.created_at, e.slug, e.title
FROM event_reviews r
JOIN events e ON e.id = r.event_id
WHERE (sqlc.arg(before_id)::bigint = 0 OR r.id < sqlc.arg(before_id)::bigint)
ORDER BY r.id DESC
LIMIT sqlc.arg(max_rows);