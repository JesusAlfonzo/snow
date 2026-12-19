-- name: CreateCSVTemplate :one
INSERT INTO csv_templates (
    user_id,
    name,
    default_account_id,
    date_format,
    delimiter,
    column_mapping
) VALUES (
    $1, $2, $3, $4, $5, $6
)
RETURNING id, user_id, name, default_account_id, date_format, delimiter, column_mapping, created_at, updated_at;

-- name: GetCSVTemplateByID :one
SELECT id, user_id, name, default_account_id, date_format, delimiter, column_mapping, created_at, updated_at
FROM csv_templates
WHERE id = $1 AND user_id = $2;

-- name: ListCSVTemplatesByUser :many
SELECT id, user_id, name, default_account_id, date_format, delimiter, column_mapping, created_at, updated_at
FROM csv_templates
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: UpdateCSVTemplate :one
UPDATE csv_templates
SET
    name = $3,
    default_account_id = $4,
    date_format = $5,
    delimiter = $6,
    column_mapping = $7,
    updated_at = NOW()
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, default_account_id, date_format, delimiter, column_mapping, created_at, updated_at;

-- name: DeleteCSVTemplate :execrows
DELETE FROM csv_templates
WHERE id = $1 AND user_id = $2;
