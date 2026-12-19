-- name: ListCurrencies :many
SELECT code, name, symbol, decimals, created_at
FROM currencies
ORDER BY code;

-- name: GetCurrency :one
SELECT code, name, symbol, decimals, created_at
FROM currencies
WHERE code = $1;
