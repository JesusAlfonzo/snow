-- name: CreateInvestment :one
INSERT INTO investments (
    user_id,
    name,
    asset_type,
    symbol,
    currency_code,
    quantity,
    cost_basis,
    current_value
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING id, user_id, name, asset_type, symbol, currency_code, quantity, cost_basis, current_value, is_active, created_at, updated_at;

-- name: GetInvestmentByID :one
SELECT id, user_id, name, asset_type, symbol, currency_code, quantity, cost_basis, current_value, is_active, created_at, updated_at
FROM investments
WHERE id = $1 AND user_id = $2;

-- name: ListInvestmentsByUser :many
SELECT id, user_id, name, asset_type, symbol, currency_code, quantity, cost_basis, current_value, is_active, created_at, updated_at
FROM investments
WHERE user_id = $1
ORDER BY is_active DESC, current_value DESC, created_at DESC;

-- name: UpdateInvestmentTotals :one
UPDATE investments
SET
    quantity = $3,
    cost_basis = $4,
    current_value = $5,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, asset_type, symbol, currency_code, quantity, cost_basis, current_value, is_active, created_at, updated_at;

-- name: DeleteInvestment :execrows
DELETE FROM investments
WHERE id = $1 AND user_id = $2;

-- name: CreateInvestmentMovement :one
INSERT INTO investment_movements (
    user_id,
    investment_id,
    transaction_id,
    movement_type,
    quantity_delta,
    amount,
    currency_code,
    exchange_rate_applied,
    ref_amount,
    movement_date,
    notes
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING id, user_id, investment_id, transaction_id, movement_type, quantity_delta, amount, currency_code, exchange_rate_applied, ref_amount, movement_date, notes, created_at;

-- name: ListInvestmentMovementsByInvestment :many
SELECT id, user_id, investment_id, transaction_id, movement_type, quantity_delta, amount, currency_code, exchange_rate_applied, ref_amount, movement_date, notes, created_at
FROM investment_movements
WHERE investment_id = $1 AND user_id = $2
ORDER BY movement_date DESC, created_at DESC;

-- name: ListInvestmentMovementsInRange :many
SELECT id, user_id, investment_id, transaction_id, movement_type, quantity_delta, amount, currency_code, exchange_rate_applied, ref_amount, movement_date, notes, created_at
FROM investment_movements
WHERE user_id = $1
  AND movement_date >= sqlc.arg('date_from')::timestamptz
  AND movement_date < sqlc.arg('date_to')::timestamptz
ORDER BY movement_date DESC;

-- name: ListConfirmedTransactionsInRange :many
SELECT id, user_id, type, account_id, destination_account_id, category_id,
       amount, currency_code, destination_amount, destination_currency_code,
       exchange_rate_applied, refuge_amount, refuge_currency_code,
       status, origin, transaction_date, notes, created_at, updated_at
FROM transactions
WHERE user_id = $1
  AND status = 'confirmado'
  AND transaction_date >= sqlc.arg('date_from')::timestamptz
  AND transaction_date < sqlc.arg('date_to')::timestamptz
ORDER BY transaction_date DESC;

-- name: ListExchangeRatesSince :many
SELECT id, from_currency, to_currency, rate, source, recorded_at, created_at
FROM exchange_rates
WHERE recorded_at >= $1
  AND to_currency = 'VES'
  AND from_currency IN ('USD', 'USDT')
  AND source IN ('BCV', 'Binance P2P')
ORDER BY recorded_at ASC;
