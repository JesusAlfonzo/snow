-- name: CreateAccount :one
INSERT INTO accounts (
    user_id,
    name,
    type,
    currency_code,
    initial_balance
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, user_id, name, type, currency_code, initial_balance, is_active, created_at, updated_at;

-- name: GetAccountByID :one
SELECT id, user_id, name, type, currency_code, initial_balance, is_active, created_at, updated_at
FROM accounts
WHERE id = $1 AND user_id = $2;

-- name: GetAccountWithBalance :one
SELECT
    a.id,
    a.user_id,
    a.name,
    a.type,
    a.currency_code,
    a.initial_balance,
    a.is_active,
    a.created_at,
    a.updated_at,
    (
        a.initial_balance
        + COALESCE((
            SELECT SUM(
                CASE
                    WHEN t.type = 'ingreso' AND t.account_id = a.id THEN t.amount
                    WHEN t.type = 'gasto' AND t.account_id = a.id THEN -t.amount
                    WHEN t.type = 'transferencia' AND t.account_id = a.id THEN -t.amount
                    WHEN t.type = 'transferencia' AND t.destination_account_id = a.id THEN COALESCE(t.destination_amount, t.amount)
                    WHEN t.type = 'ajuste_cambiario' AND t.account_id = a.id THEN t.amount
                    ELSE 0
                END
            )
            FROM transactions t
            WHERE t.user_id = a.user_id
              AND t.status = 'confirmado'
              AND (t.account_id = a.id OR t.destination_account_id = a.id)
        ), 0)
    )::NUMERIC(18, 4) AS current_balance
FROM accounts a
WHERE a.id = $1 AND a.user_id = $2;

-- name: ListAccountsWithBalanceByUser :many
SELECT
    a.id,
    a.user_id,
    a.name,
    a.type,
    a.currency_code,
    a.initial_balance,
    a.is_active,
    a.created_at,
    a.updated_at,
    (
        a.initial_balance
        + COALESCE((
            SELECT SUM(
                CASE
                    WHEN t.type = 'ingreso' AND t.account_id = a.id THEN t.amount
                    WHEN t.type = 'gasto' AND t.account_id = a.id THEN -t.amount
                    WHEN t.type = 'transferencia' AND t.account_id = a.id THEN -t.amount
                    WHEN t.type = 'transferencia' AND t.destination_account_id = a.id THEN COALESCE(t.destination_amount, t.amount)
                    WHEN t.type = 'ajuste_cambiario' AND t.account_id = a.id THEN t.amount
                    ELSE 0
                END
            )
            FROM transactions t
            WHERE t.user_id = a.user_id
              AND t.status = 'confirmado'
              AND (t.account_id = a.id OR t.destination_account_id = a.id)
        ), 0)
    )::NUMERIC(18, 4) AS current_balance
FROM accounts a
WHERE a.user_id = $1
ORDER BY a.created_at ASC;

-- name: UpdateAccount :one
UPDATE accounts
SET
    name = $3,
    type = $4,
    initial_balance = $5,
    is_active = $6,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, type, currency_code, initial_balance, is_active, created_at, updated_at;

-- name: DeleteAccount :execrows
DELETE FROM accounts
WHERE id = $1 AND user_id = $2;
