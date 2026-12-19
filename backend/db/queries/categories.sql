-- name: CreateCategory :one
INSERT INTO categories (
    user_id,
    name,
    type,
    parent_id,
    is_ant_expense
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING id, user_id, name, type, parent_id, is_ant_expense, created_at, updated_at;

-- name: GetCategoryByID :one
SELECT id, user_id, name, type, parent_id, is_ant_expense, created_at, updated_at
FROM categories
WHERE id = $1 AND user_id = $2;

-- name: ListCategoriesByUser :many
SELECT id, user_id, name, type, parent_id, is_ant_expense, created_at, updated_at
FROM categories
WHERE user_id = $1
  AND (sqlc.narg('type')::varchar IS NULL OR type = sqlc.narg('type'))
ORDER BY type ASC, name ASC;

-- name: UpdateCategory :one
UPDATE categories
SET
    name = $3,
    type = $4,
    parent_id = $5,
    is_ant_expense = $6,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, type, parent_id, is_ant_expense, created_at, updated_at;

-- name: DeleteCategory :execrows
DELETE FROM categories
WHERE id = $1 AND user_id = $2;
