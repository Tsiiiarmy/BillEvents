-- name: CreateUser :one
-- No role here: every new account starts as 'customer' (the column default).
INSERT INTO users (name, email, phone, password_hash)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetUserByEmail :one
SELECT * FROM users WHERE email = $1;

-- name: GetUserByPhone :one
SELECT * FROM users WHERE phone = $1;

-- name: GetUserByID :one
SELECT * FROM users WHERE id = $1;

-- name: UpdateUserProfile :one
UPDATE users
SET name = sqlc.arg(name), email = sqlc.arg(email), phone = sqlc.arg(phone), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: SetUserPassword :exec
UPDATE users SET password_hash = sqlc.arg(password_hash), updated_at = now()
WHERE id = sqlc.arg(id);

-- name: CreateSession :exec
INSERT INTO sessions (token_hash, user_id, expires_at)
VALUES ($1, $2, $3);

-- name: GetSessionUser :one
-- Who owns this ticket? Expired tickets find nobody.
SELECT * FROM users
WHERE id = (SELECT user_id FROM sessions WHERE token_hash = $1 AND expires_at > now());

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: DeleteOtherSessions :exec
DELETE FROM sessions
WHERE user_id = sqlc.arg(user_id) AND token_hash <> sqlc.arg(token_hash);

-- name: DeleteExpiredSessions :exec
DELETE FROM sessions WHERE user_id = $1 AND expires_at <= now();

-- name: RecordSignIn :exec
INSERT INTO sign_ins (user_id) VALUES ($1);

-- name: TouchLastSignIn :exec
UPDATE users SET last_sign_in_at = now() WHERE id = $1;

-- name: ListUsers :many
-- Newest accounts first. The bookmark is (created_at, id), walking backwards in time.
SELECT u.id, u.name, u.email, u.phone, u.role, u.created_at, u.last_sign_in_at,
       (SELECT count(*) FROM sessions s WHERE s.user_id = u.id AND s.expires_at > now())::bigint AS live_sessions
FROM users u
WHERE (u.created_at, u.id) < (sqlc.arg(before_time)::timestamptz, sqlc.arg(before_id)::uuid)
  AND (sqlc.narg(search)::text IS NULL
       OR u.name  ILIKE '%' || sqlc.narg(search)::text || '%'
       OR u.email ILIKE '%' || sqlc.narg(search)::text || '%'
       OR u.phone LIKE  '%' || sqlc.narg(search)::text || '%')
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(max_rows);

-- name: CountUserStats :one
SELECT
    (SELECT count(*) FROM users)::bigint                                                             AS total_users,
    (SELECT count(*) FROM users WHERE created_at > now() - interval '7 days')::bigint                AS new_this_week,
    (SELECT count(DISTINCT user_id) FROM sign_ins WHERE created_at > now() - interval '24 hours')::bigint AS signed_in_today,
    (SELECT count(DISTINCT user_id) FROM sessions WHERE expires_at > now())::bigint                  AS with_live_session;

-- name: ListSignIns :many
SELECT s.id, s.created_at, u.id AS user_id, u.name, u.email, u.role
FROM sign_ins s
JOIN users u ON u.id = s.user_id
WHERE s.id < sqlc.arg(before_id)
ORDER BY s.id DESC
LIMIT sqlc.arg(max_rows);

-- name: ListOwnersForUpdate :many
-- Locks every Owner row, always in the same order, so two role changes can't
-- both believe "there is still another Owner".
SELECT id FROM users WHERE role = 'owner' ORDER BY id FOR UPDATE;

-- name: GetUserForUpdate :one
SELECT * FROM users WHERE id = $1 FOR UPDATE;

-- name: SetUserRole :one
UPDATE users SET role = sqlc.arg(role), updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: InsertRoleChange :exec
INSERT INTO staff_role_changes (user_id, from_role, to_role, changed_by)
VALUES ($1, $2, $3, $4);

-- name: DeleteUserSessions :exec
DELETE FROM sessions WHERE user_id = $1;

-- name: ListStaff :many
SELECT u.id, u.name, u.email, u.phone, u.role, u.created_at, u.last_sign_in_at,
       (SELECT count(*) FROM sessions s WHERE s.user_id = u.id AND s.expires_at > now())::bigint AS live_sessions
FROM users u
WHERE u.role <> 'customer'
ORDER BY u.name, u.id
LIMIT 200;

-- name: ListRoleChanges :many
SELECT c.id, c.from_role, c.to_role, c.changed_by, c.created_at, u.name AS user_name, u.email AS user_email
FROM staff_role_changes c
JOIN users u ON u.id = c.user_id
ORDER BY c.id DESC
LIMIT 100;