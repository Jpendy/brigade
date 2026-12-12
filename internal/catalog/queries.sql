-- name: ListRestaurants :many
-- Ordered by name, then id, so the order is stable and has the unique key cursor pagination will need (R10).
SELECT id, name
FROM catalog.restaurants
ORDER BY name, id;

-- name: GetRestaurant :one
SELECT id, name
FROM catalog.restaurants
WHERE id = $1;

-- name: ListAvailableMenuItems :many
SELECT id, name, description, price_cents
FROM catalog.menu_items
WHERE restaurant_id = $1 AND available
ORDER BY name, id;
