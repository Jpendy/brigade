-- name: CreateOrder :one
INSERT INTO orders.orders (customer_id, restaurant_id, subtotal_cents)
VALUES ($1, $2, $3)
RETURNING id, created_at;

-- name: CreateOrderItem :exec
INSERT INTO orders.order_items (order_id, menu_item_id, name, unit_price_cents, quantity)
VALUES ($1, $2, $3, $4, $5);

-- name: GetOrder :one
-- Another customer's order is no row, the same as a missing one.
SELECT id, customer_id, restaurant_id, subtotal_cents, created_at
FROM orders.orders
WHERE id = $1 AND customer_id = $2;

-- name: ListOrderItems :many
-- Ordered by id (UUIDv7), so lines come back in the order they were placed.
SELECT menu_item_id, name, unit_price_cents, quantity
FROM orders.order_items
WHERE order_id = $1
ORDER BY id;
