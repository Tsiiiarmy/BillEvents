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