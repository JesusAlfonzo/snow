-- name: CreateUser :one
INSERT INTO users (
    email,
    password_hash,
    name,
    default_currency
) VALUES (
    $1, $2, $3, $4
)
RETURNING id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at;

-- name: GetUserByEmail :one
SELECT id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at
FROM users
WHERE email = $1;

-- name: GetUserByID :one
SELECT id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at
FROM users
WHERE id = $1;

-- name: GetUserByTelegramChatID :one
SELECT id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at
FROM users
WHERE telegram_chat_id = $1;

-- name: LinkUserTelegramChatID :one
UPDATE users
SET telegram_chat_id = $2, updated_at = NOW()
WHERE id = $1
RETURNING id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at;

-- name: UnlinkUserTelegramChatID :one
UPDATE users
SET telegram_chat_id = NULL, updated_at = NOW()
WHERE id = $1
RETURNING id, email, password_hash, name, default_currency, telegram_chat_id, created_at, updated_at;
