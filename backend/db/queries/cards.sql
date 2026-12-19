-- name: CreateCard :one
INSERT INTO cards (
    user_id,
    account_id,
    name,
    brand,
    last4,
    card_type,
    currency_code,
    credit_limit,
    cutoff_day,
    payment_due_day
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING id, user_id, account_id, name, brand, last4, card_type, currency_code, credit_limit, cutoff_day, payment_due_day, is_active, created_at, updated_at;

-- name: GetCardByID :one
SELECT id, user_id, account_id, name, brand, last4, card_type, currency_code, credit_limit, cutoff_day, payment_due_day, is_active, created_at, updated_at
FROM cards
WHERE id = $1 AND user_id = $2;

-- name: ListCardsByUser :many
SELECT id, user_id, account_id, name, brand, last4, card_type, currency_code, credit_limit, cutoff_day, payment_due_day, is_active, created_at, updated_at
FROM cards
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: UpdateCard :one
UPDATE cards
SET
    name = $3,
    brand = $4,
    last4 = $5,
    card_type = $6,
    credit_limit = $7,
    cutoff_day = $8,
    payment_due_day = $9,
    is_active = $10,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, account_id, name, brand, last4, card_type, currency_code, credit_limit, cutoff_day, payment_due_day, is_active, created_at, updated_at;

-- name: DeleteCard :execrows
DELETE FROM cards
WHERE id = $1 AND user_id = $2;

-- name: ListActiveCreditCardsForReminders :many
SELECT
    c.id,
    c.user_id,
    c.account_id,
    c.name,
    c.brand,
    c.last4,
    c.currency_code,
    c.credit_limit,
    c.cutoff_day,
    c.payment_due_day,
    u.telegram_chat_id,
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
    )::NUMERIC(18, 4) AS account_balance
FROM cards c
INNER JOIN accounts a ON a.id = c.account_id
INNER JOIN users u ON u.id = c.user_id
WHERE c.is_active = TRUE
  AND c.card_type = 'credito'
  AND u.telegram_chat_id IS NOT NULL;

-- name: CreateCardInstallment :one
INSERT INTO card_installments (
    user_id,
    card_id,
    transaction_id,
    description,
    total_amount,
    installments_total,
    installments_paid,
    installment_amount,
    next_due_date,
    status
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING id, user_id, card_id, transaction_id, description, total_amount, installments_total, installments_paid, installment_amount, next_due_date, status, created_at, updated_at;

-- name: ListCardInstallmentsByUser :many
SELECT id, user_id, card_id, transaction_id, description, total_amount, installments_total, installments_paid, installment_amount, next_due_date, status, created_at, updated_at
FROM card_installments
WHERE user_id = $1
ORDER BY status ASC, next_due_date ASC, created_at DESC;

-- name: DeleteCardInstallment :execrows
DELETE FROM card_installments
WHERE id = $1 AND user_id = $2;
