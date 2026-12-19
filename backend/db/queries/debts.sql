-- name: CreateDebt :one
INSERT INTO debts (
    user_id,
    direction,
    counterparty,
    original_amount,
    currency_code,
    issued_at,
    due_at,
    notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, user_id, direction, counterparty, original_amount, currency_code, issued_at, due_at, status, notes, created_at, updated_at;

-- name: GetDebtByID :one
SELECT id, user_id, direction, counterparty, original_amount, currency_code, issued_at, due_at, status, notes, created_at, updated_at
FROM debts
WHERE id = $1 AND user_id = $2;

-- name: GetDebtWithSummary :one
SELECT
    d.id,
    d.user_id,
    d.direction,
    d.counterparty,
    d.original_amount,
    d.currency_code,
    d.issued_at,
    d.due_at,
    d.status,
    d.notes,
    d.created_at,
    d.updated_at,
    COALESCE(SUM(dp.amount_in_debt_currency), 0)::NUMERIC(18, 4) AS paid_amount,
    (d.original_amount - COALESCE(SUM(dp.amount_in_debt_currency), 0))::NUMERIC(18, 4) AS remaining_amount
FROM debts d
LEFT JOIN debt_payments dp ON dp.debt_id = d.id
WHERE d.id = $1 AND d.user_id = $2
GROUP BY d.id;

-- name: ListDebtsWithSummaryByUser :many
SELECT
    d.id,
    d.user_id,
    d.direction,
    d.counterparty,
    d.original_amount,
    d.currency_code,
    d.issued_at,
    d.due_at,
    d.status,
    d.notes,
    d.created_at,
    d.updated_at,
    COALESCE(SUM(dp.amount_in_debt_currency), 0)::NUMERIC(18, 4) AS paid_amount,
    (d.original_amount - COALESCE(SUM(dp.amount_in_debt_currency), 0))::NUMERIC(18, 4) AS remaining_amount
FROM debts d
LEFT JOIN debt_payments dp ON dp.debt_id = d.id
WHERE d.user_id = $1
  AND (sqlc.narg('direction')::varchar IS NULL OR d.direction = sqlc.narg('direction'))
  AND (sqlc.narg('status')::varchar IS NULL OR d.status = sqlc.narg('status'))
GROUP BY d.id
ORDER BY d.status ASC, d.due_at ASC NULLS LAST, d.created_at DESC;

-- name: UpdateDebt :one
UPDATE debts
SET
    direction = $3,
    counterparty = $4,
    original_amount = $5,
    issued_at = $6,
    due_at = $7,
    status = $8,
    notes = $9,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, direction, counterparty, original_amount, currency_code, issued_at, due_at, status, notes, created_at, updated_at;

-- name: UpdateDebtStatus :one
UPDATE debts
SET
    status = $3,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, direction, counterparty, original_amount, currency_code, issued_at, due_at, status, notes, created_at, updated_at;

-- name: DeleteDebt :execrows
DELETE FROM debts
WHERE id = $1 AND user_id = $2;

-- name: CreateDebtPayment :one
INSERT INTO debt_payments (
    debt_id,
    transaction_id,
    amount_in_debt_currency,
    exchange_rate_applied
) VALUES (
    $1, $2, $3, $4
)
RETURNING id, debt_id, transaction_id, amount_in_debt_currency, exchange_rate_applied, created_at;

-- name: SumDebtPayments :one
SELECT COALESCE(SUM(amount_in_debt_currency), 0)::NUMERIC(18, 4) AS total_paid
FROM debt_payments
WHERE debt_id = $1;

-- name: ListDebtPaymentsByDebt :many
SELECT
    dp.id,
    dp.debt_id,
    dp.transaction_id,
    dp.amount_in_debt_currency,
    dp.exchange_rate_applied,
    dp.created_at
FROM debt_payments dp
INNER JOIN debts d ON d.id = dp.debt_id
WHERE dp.debt_id = $1 AND d.user_id = $2
ORDER BY dp.created_at ASC;
