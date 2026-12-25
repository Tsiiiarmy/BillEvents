-- name: GetSellableEvent :one
-- Only a published event that hasn't started can sell tickets.
SELECT id, slug, title, venue, city, starts_at
FROM events
WHERE slug = $1 AND status = 'published' AND starts_at > now();

-- name: ListTiersForSale :many
SELECT id, code, name, price_santim
FROM ticket_tiers
WHERE event_id = $1;

-- name: ReserveTickets :execrows
-- "Take n, but only if n are still free." One statement, so no two buyers can both win.
-- It reports how many rows changed: 0 means there weren't enough left.
UPDATE ticket_tiers
SET reserved = reserved + sqlc.arg(n)
WHERE id = sqlc.arg(id) AND reserved + sqlc.arg(n) <= quantity;

-- name: ReleaseTickets :exec
UPDATE ticket_tiers
SET reserved = GREATEST(reserved - sqlc.arg(n), 0)
WHERE id = sqlc.arg(id);

-- name: GetOrderByKey :one
SELECT * FROM orders WHERE user_id = $1 AND idempotency_key = $2;

-- name: CreateOrder :one
INSERT INTO orders (ref, user_id, event_id, subtotal_santim, fee_santim, total_santim,
                    contact_name, contact_email, contact_phone, idempotency_key, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: CreateOrderItem :exec
INSERT INTO order_items (order_id, tier_id, tier_name, unit_price_santim, quantity)
VALUES ($1, $2, $3, $4, $5);

-- name: GetOwnedOrder :one
SELECT * FROM orders WHERE ref = sqlc.arg(ref) AND user_id = sqlc.arg(user_id);

-- name: GetOwnedOrderForUpdate :one
SELECT * FROM orders WHERE ref = sqlc.arg(ref) AND user_id = sqlc.arg(user_id) FOR UPDATE;

-- name: GetOrderEvent :one
SELECT slug, title, venue, city, starts_at FROM events WHERE id = $1;

-- name: ListOrderItems :many
SELECT tier_id, tier_name, unit_price_santim, quantity
FROM order_items
WHERE order_id = $1
ORDER BY unit_price_santim, tier_name;

-- name: SetOrderStatus :one
UPDATE orders SET status = sqlc.arg(status), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: MarkOrderPaid :one
UPDATE orders
SET status = 'paid', paid_at = now(), payment_method = sqlc.arg(payment_method), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: CreateTicket :exec
INSERT INTO tickets (order_id, tier_id, code) VALUES ($1, $2, $3);

-- name: ListOrderTickets :many
SELECT t.code, t.status, t.used_at, i.tier_name
FROM tickets t
JOIN order_items i ON i.order_id = t.order_id AND i.tier_id = t.tier_id
WHERE t.order_id = $1
ORDER BY i.unit_price_santim, t.code;

-- name: ListOrdersForUser :many
SELECT o.ref, o.status, o.total_santim, o.created_at, o.expires_at, o.paid_at,
       e.slug AS event_slug, e.title AS event_title, e.venue AS event_venue, e.city AS event_city, e.starts_at AS event_starts_at,
       (SELECT count(*) FROM tickets t WHERE t.order_id = o.id)::bigint AS ticket_count
FROM orders o
JOIN events e ON e.id = o.event_id
WHERE o.user_id = $1
ORDER BY o.created_at DESC
LIMIT 50;

-- name: ListExpiredOrders :many
-- SKIP LOCKED: if another copy of the server is already handling an order, take a different one.
SELECT id FROM orders
WHERE status = 'pending' AND expires_at <= now()
ORDER BY expires_at
LIMIT 100
FOR UPDATE SKIP LOCKED;



-- ───────────── The gate ─────────────

-- name: GetGateEvent :one
-- The event, but ONLY if this account owns it: event → its application → that application's account.
SELECT e.id, e.slug, e.title
FROM events e
JOIN event_owners eo ON eo.event_id = e.id
JOIN application_owners ao ON ao.application_id = eo.application_id
WHERE e.slug = sqlc.arg(slug) AND ao.user_id = sqlc.arg(user_id);

-- name: GetTicketForGate :one
SELECT t.id, t.status, t.used_at, i.tier_name, o.event_id, o.contact_name, o.ref AS order_ref
FROM tickets t
JOIN orders o ON o.id = t.order_id
JOIN order_items i ON i.order_id = t.order_id AND i.tier_id = t.tier_id
WHERE t.code = $1;

-- name: UseTicket :execrows
-- "Let them in, but only if nobody has been let in on this ticket." One statement, one winner.
UPDATE tickets SET status = 'used', used_at = now()
WHERE id = $1 AND status = 'valid';

-- name: UnuseTicket :execrows
UPDATE tickets SET status = 'valid', used_at = NULL
WHERE id = $1 AND status = 'used';

-- name: RecordScan :exec
INSERT INTO ticket_scans (ticket_id, event_id, scanned_by, result)
VALUES ($1, $2, $3, $4);

-- name: GateCounts :one
SELECT count(*) FILTER (WHERE t.status = 'used')::bigint            AS checked_in,
       count(*) FILTER (WHERE t.status IN ('valid', 'used'))::bigint AS total
FROM tickets t
JOIN orders o ON o.id = t.order_id
WHERE o.event_id = $1;


-- ───────────── Back office (read-only) ─────────────

-- name: StaffListOrders :many
SELECT o.id, o.ref, o.status, o.total_santim, o.created_at, o.paid_at,
       o.contact_name, o.contact_email,
       e.slug AS event_slug, e.title AS event_title,
       (SELECT COALESCE(sum(i.quantity), 0) FROM order_items i WHERE i.order_id = o.id)::bigint AS ticket_count
FROM orders o
JOIN events e ON e.id = o.event_id
WHERE (sqlc.arg(status)::text = '' OR o.status = sqlc.arg(status)::text)
  AND (sqlc.arg(exact)::text = ''
       OR o.ref = sqlc.arg(exact)::text
       OR o.contact_email ILIKE sqlc.arg(pattern)::text
       OR o.contact_phone LIKE sqlc.arg(pattern)::text
       OR o.contact_name ILIKE sqlc.arg(pattern)::text
       OR e.title ILIKE sqlc.arg(pattern)::text
       OR EXISTS (SELECT 1 FROM tickets t WHERE t.order_id = o.id AND t.code = sqlc.arg(exact)::text))
  -- The bookmark: "continue after this order" (newest first).
  AND (NOT sqlc.arg(has_cursor)::bool
       OR (o.created_at, o.id) < (sqlc.arg(before_at)::timestamptz, sqlc.arg(before_id)::uuid))
ORDER BY o.created_at DESC, o.id DESC
LIMIT sqlc.arg(n)::int;

-- name: StaffOrderStats :one
SELECT count(*) FILTER (WHERE status = 'paid')::bigint                            AS paid_orders,
       count(*) FILTER (WHERE status = 'pending')::bigint                         AS open_holds,
       COALESCE(sum(total_santim) FILTER (WHERE status = 'paid'), 0)::bigint      AS paid_santim,
       COALESCE(sum(fee_santim) FILTER (WHERE status = 'paid'), 0)::bigint        AS fee_santim,
       (SELECT count(*) FROM tickets WHERE status IN ('valid', 'used'))::bigint   AS tickets_issued,
       (SELECT count(*) FROM tickets WHERE status = 'used')::bigint               AS tickets_used
FROM orders;

-- name: StaffGetOrder :one
SELECT sqlc.embed(o), u.name AS account_name, u.email AS account_email
FROM orders o
JOIN users u ON u.id = o.user_id
WHERE o.ref = $1;

-- name: ListOrderScans :many
SELECT s.result, s.created_at, t.code, u.name AS scanned_by
FROM ticket_scans s
JOIN tickets t ON t.id = s.ticket_id
JOIN users u ON u.id = s.scanned_by
WHERE t.order_id = $1
ORDER BY s.created_at DESC
LIMIT 100;


-- ───────────── Back office: doors and organizers (read-only) ─────────────

-- name: StaffGateEvents :many
-- One row per event that has issued tickets, with how its door is going.
SELECT e.slug, e.title, e.venue, e.city, e.starts_at, e.status,
       count(t.id) FILTER (WHERE t.status IN ('valid', 'used'))::bigint AS issued,
       count(t.id) FILTER (WHERE t.status = 'used')::bigint             AS checked_in,
       (SELECT count(*) FROM ticket_scans s
         WHERE s.event_id = e.id AND s.result = 'already_used')::bigint AS refused,
       -- 'epoch' (1970) stands for "never scanned"; the handler turns it into null.
       COALESCE((SELECT max(s.created_at) FROM ticket_scans s WHERE s.event_id = e.id),
                'epoch'::timestamptz)::timestamptz                      AS last_scan_at
FROM events e
JOIN orders o ON o.event_id = e.id
JOIN tickets t ON t.order_id = o.id
GROUP BY e.id
ORDER BY e.starts_at DESC
LIMIT 100;

-- name: StaffRecentScans :many
SELECT s.result, s.created_at, t.code, u.name AS scanned_by,
       e.slug AS event_slug, e.title AS event_title, o.ref AS order_ref
FROM ticket_scans s
JOIN tickets t ON t.id = s.ticket_id
JOIN orders o ON o.id = t.order_id
JOIN events e ON e.id = s.event_id
JOIN users u ON u.id = s.scanned_by
ORDER BY s.created_at DESC
LIMIT 50;

-- name: StaffOrganizers :many
-- An organizer is an APPROVED application. Its account and its events hang off it.
SELECT a.ref, a.full_name, a.org_name, a.organizer_type, a.city, a.reviewed_at,
       u.email AS account_email,
       (SELECT count(*) FROM event_owners eo WHERE eo.application_id = a.id)::bigint AS events,
       (SELECT count(*) FROM event_owners eo JOIN events e ON e.id = eo.event_id
         WHERE eo.application_id = a.id AND e.status IN ('published', 'sold_out'))::bigint AS on_sale
FROM organizer_applications a
LEFT JOIN application_owners ao ON ao.application_id = a.id
LEFT JOIN users u ON u.id = ao.user_id
WHERE a.status = 'approved'
ORDER BY a.reviewed_at DESC NULLS LAST
LIMIT 200;