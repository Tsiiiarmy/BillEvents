-- name: ListPublicEvents :many
-- One query gives the page AND each event's lowest price (no N+1).
-- Every filter is optional: NULL means "don't filter by this".
SELECT e.id, e.slug, e.title, e.category, e.venue, e.city, e.starts_at, e.image_key,
       e.featured, e.status,
       COALESCE((SELECT min(t.price_santim) FROM ticket_tiers t WHERE t.event_id = e.id), 0)::bigint AS price_from_santim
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
SELECT code, name, price_santim, note
FROM ticket_tiers
WHERE event_id = $1
ORDER BY sort_order, price_santim;