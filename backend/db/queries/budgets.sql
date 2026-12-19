-- name: CreateBudget :one
INSERT INTO budgets (
    user_id,
    category_id,
    currency_code,
    monthly_limit,
    alert_threshold_pct
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, user_id, category_id, currency_code, monthly_limit, alert_threshold_pct, is_active, created_at, updated_at;

-- name: GetBudgetByID :one
SELECT id, user_id, category_id, currency_code, monthly_limit, alert_threshold_pct, is_active, created_at, updated_at
FROM budgets
WHERE id = $1 AND user_id = $2;

-- name: GetBudgetByUserAndCategory :one
SELECT id, user_id, category_id, currency_code, monthly_limit, alert_threshold_pct, is_active, created_at, updated_at
FROM budgets
WHERE user_id = $1 AND category_id = $2 AND is_active = TRUE;

-- name: ListBudgetsByUser :many
SELECT id, user_id, category_id, currency_code, monthly_limit, alert_threshold_pct, is_active, created_at, updated_at
FROM budgets
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: UpdateBudget :one
UPDATE budgets
SET
    monthly_limit = $3,
    alert_threshold_pct = $4,
    is_active = $5,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, category_id, currency_code, monthly_limit, alert_threshold_pct, is_active, created_at, updated_at;

-- name: DeleteBudget :execrows
DELETE FROM budgets
WHERE id = $1 AND user_id = $2;

-- name: SumConfirmedExpensesByCategoryInRange :many
SELECT
    category_id,
    COALESCE(SUM(refuge_amount), 0)::NUMERIC(18, 4) AS total_spent
FROM transactions
WHERE user_id = $1
  AND type = 'gasto'
  AND status = 'confirmado'
  AND category_id IS NOT NULL
  AND transaction_date >= sqlc.arg('date_from')::timestamptz
  AND transaction_date < sqlc.arg('date_to')::timestamptz
GROUP BY category_id;

-- name: ListConfirmedExpensesWithCategoryInRange :many
SELECT
    t.id,
    t.amount,
    t.currency_code,
    t.refuge_amount,
    t.refuge_currency_code,
    t.transaction_date,
    t.notes,
    t.category_id,
    COALESCE(c.name, 'Sin categoría')::varchar AS category_name,
    COALESCE(c.is_ant_expense, FALSE)::boolean AS is_ant_expense
FROM transactions t
LEFT JOIN categories c ON c.id = t.category_id
WHERE t.user_id = $1
  AND t.type = 'gasto'
  AND t.status = 'confirmado'
  AND t.transaction_date >= sqlc.arg('date_from')::timestamptz
  AND t.transaction_date < sqlc.arg('date_to')::timestamptz
ORDER BY t.transaction_date DESC;

-- name: ListUsersWithTelegram :many
SELECT id, email, name, default_currency, telegram_chat_id
FROM users
WHERE telegram_chat_id IS NOT NULL;
