-- name: CreateTransaction :one
INSERT INTO transactions (
    user_id,
    type,
    account_id,
    destination_account_id,
    category_id,
    amount,
    currency_code,
    destination_amount,
    destination_currency_code,
    exchange_rate_applied,
    refuge_amount,
    refuge_currency_code,
    status,
    origin,
    transaction_date,
    notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16
)
RETURNING id, user_id, type, account_id, destination_account_id, category_id,
          amount, currency_code, destination_amount, destination_currency_code,
          exchange_rate_applied, refuge_amount, refuge_currency_code,
          status, origin, transaction_date, notes, created_at, updated_at;

-- name: GetTransactionByID :one
SELECT id, user_id, type, account_id, destination_account_id, category_id,
       amount, currency_code, destination_amount, destination_currency_code,
       exchange_rate_applied, refuge_amount, refuge_currency_code,
       status, origin, transaction_date, notes, created_at, updated_at
FROM transactions
WHERE id = $1 AND user_id = $2;

-- name: ListTransactions :many
SELECT id, user_id, type, account_id, destination_account_id, category_id,
       amount, currency_code, destination_amount, destination_currency_code,
       exchange_rate_applied, refuge_amount, refuge_currency_code,
       status, origin, transaction_date, notes, created_at, updated_at
FROM transactions
WHERE user_id = $1
  AND (
      sqlc.narg('account_id')::uuid IS NULL
      OR account_id = sqlc.narg('account_id')
      OR destination_account_id = sqlc.narg('account_id')
  )
  AND (sqlc.narg('type')::varchar IS NULL OR type = sqlc.narg('type'))
  AND (sqlc.narg('category_id')::uuid IS NULL OR category_id = sqlc.narg('category_id'))
  AND (sqlc.narg('status')::varchar IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('date_from')::timestamptz IS NULL OR transaction_date >= sqlc.narg('date_from'))
  AND (sqlc.narg('date_to')::timestamptz IS NULL OR transaction_date <= sqlc.narg('date_to'))
ORDER BY transaction_date DESC, created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateTransactionStatus :one
UPDATE transactions
SET
    status = $3,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, type, account_id, destination_account_id, category_id,
          amount, currency_code, destination_amount, destination_currency_code,
          exchange_rate_applied, refuge_amount, refuge_currency_code,
          status, origin, transaction_date, notes, created_at, updated_at;

-- name: UpdateTransactionAmountAndConfirm :one
UPDATE transactions
SET
    amount = $3,
    exchange_rate_applied = $4,
    refuge_amount = $5,
    status = 'confirmado',
    updated_at = NOW()
WHERE id = $1 AND user_id = $2 AND status = 'pendiente'
RETURNING id, user_id, type, account_id, destination_account_id, category_id,
          amount, currency_code, destination_amount, destination_currency_code,
          exchange_rate_applied, refuge_amount, refuge_currency_code,
          status, origin, transaction_date, notes, created_at, updated_at;

-- name: ExistsDuplicateCSVTransaction :one
SELECT EXISTS (
    SELECT 1
    FROM transactions
    WHERE user_id = $1
      AND account_id = $2
      AND amount = $3
      AND type = $4
      AND DATE(transaction_date AT TIME ZONE 'UTC') = DATE(sqlc.arg('transaction_date')::timestamptz AT TIME ZONE 'UTC')
      AND notes = $5
) AS exists;

-- name: DeleteTransaction :execrows
DELETE FROM transactions
WHERE id = $1 AND user_id = $2;
