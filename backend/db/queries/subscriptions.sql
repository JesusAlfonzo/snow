-- name: CreateSubscription :one
INSERT INTO subscriptions (
    user_id,
    name,
    expected_amount,
    currency_code,
    account_id,
    category_id,
    frequency,
    billing_day,
    next_run_at,
    status
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at;

-- name: GetSubscriptionByID :one
SELECT id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at
FROM subscriptions
WHERE id = $1 AND user_id = $2;

-- name: ListSubscriptionsByUser :many
SELECT id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at
FROM subscriptions
WHERE user_id = $1
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status'))
ORDER BY next_run_at ASC, name ASC;

-- name: UpdateSubscription :one
UPDATE subscriptions
SET
    name = $3,
    expected_amount = $4,
    currency_code = $5,
    account_id = $6,
    category_id = $7,
    frequency = $8,
    billing_day = $9,
    next_run_at = $10,
    status = $11,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at;

-- name: DeleteSubscription :execrows
DELETE FROM subscriptions
WHERE id = $1 AND user_id = $2;

-- name: ListDueSubscriptions :many
SELECT id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at
FROM subscriptions
WHERE status = 'activa'
  AND next_run_at <= $1
ORDER BY next_run_at ASC, created_at ASC;

-- name: AdvanceSubscriptionNextRun :one
UPDATE subscriptions
SET
    next_run_at = $3,
    updated_at = NOW()
WHERE id = $1
  AND next_run_at = $2
  AND status = 'activa'
RETURNING id, user_id, name, expected_amount, currency_code, account_id, category_id, frequency, billing_day, next_run_at, status, created_at, updated_at;
