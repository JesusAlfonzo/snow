-- name: CreateExchangeRate :one
INSERT INTO exchange_rates (
    from_currency,
    to_currency,
    rate,
    source,
    recorded_at
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, from_currency, to_currency, rate, source, recorded_at, created_at;

-- name: GetLatestExchangeRateByPair :one
SELECT id, from_currency, to_currency, rate, source, recorded_at, created_at
FROM exchange_rates
WHERE from_currency = $1
  AND to_currency = $2
ORDER BY recorded_at DESC, created_at DESC
LIMIT 1;

-- name: GetLatestExchangeRateByPairAndSource :one
SELECT id, from_currency, to_currency, rate, source, recorded_at, created_at
FROM exchange_rates
WHERE from_currency = $1
  AND to_currency = $2
  AND source = $3
ORDER BY recorded_at DESC, created_at DESC
LIMIT 1;

-- name: ListExchangeRates :many
SELECT id, from_currency, to_currency, rate, source, recorded_at, created_at
FROM exchange_rates
WHERE (sqlc.narg('from_currency')::varchar IS NULL OR from_currency = sqlc.narg('from_currency'))
  AND (sqlc.narg('to_currency')::varchar IS NULL OR to_currency = sqlc.narg('to_currency'))
  AND (sqlc.narg('source')::varchar IS NULL OR source = sqlc.narg('source'))
ORDER BY recorded_at DESC, created_at DESC
LIMIT $1 OFFSET $2;
