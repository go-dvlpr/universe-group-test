-- name: CreateProduct :one
INSERT INTO products (
    id,
    name,
    description,
    price
) VALUES (
    $1,
    $2,
    $3,
    $4
)
RETURNING id, name, description, price, created_at, updated_at;

-- name: DeleteProduct :execrows
DELETE FROM products
WHERE id = $1;

-- name: ListProducts :many
SELECT id, name, description, price, created_at, updated_at
FROM products
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_limit)::int
OFFSET sqlc.arg(page_offset)::int;

-- name: ProductNameExists :one
SELECT EXISTS(
    SELECT 1
    FROM products
    WHERE name = $1
);
