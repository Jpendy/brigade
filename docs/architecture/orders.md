# Orders domain

The orders customers place and the lines in them. It owns the `orders` schema in [Postgres](postgres.md). Code:
`internal/orders/`.

## HTTP API (`ordershttp`)

| Route | Returns |
|---|---|
| `POST /orders` | 201 and the placed order, priced from the menu |
| `GET /orders/{id}` | The order with its lines; 404 if there's none |

`POST /orders` checks the request's shape at the trust boundary: a customer, a restaurant, 1 to 50 lines, quantities
1 to 99, a body under 64 KiB. Failing that is a 400. A missing restaurant is a 404, and items the restaurant can't
sell are a 422 that lists their IDs.

## Service API (`orders.Service`)

| Method | Does |
|---|---|
| `Place` | Prices each line from the [catalog](catalog.md)'s current menu, then saves the order and its lines in one transaction. Fails with `UnavailableError` if any item is missing, unavailable or on another restaurant's menu. |
| `Get` | The order and its lines, or `ErrOrderNotFound` |

## Rules

- **The price comes from the menu,** never the request: a client can't name its own price.
- **An order is a record of what was charged.** Each line copies the item's name and price at placement, and the
  subtotal is computed once and never recomputed.
- **All or nothing.** The order and its lines are written in one transaction.

## Data

- `orders`: customer, restaurant, subtotal in cents, time placed. No foreign key to customers yet: that table comes
  with auth.
- `order_items`: belongs to one order; the menu item, its name and unit price as copied, and the quantity.
