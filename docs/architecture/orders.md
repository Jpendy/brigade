# Orders domain

The orders customers place and the lines in them. It owns the `orders` schema in [Postgres](postgres.md). Code:
`internal/orders/`.

## API

`brigade.orders.v1.OrderService`, served by `ordershttp`. Defined in `proto/brigade/orders/v1/orders.proto` and served over gRPC and JSON
([ADR-0008](../adr/0008-api-contract.md)).

| Method | Returns |
|---|---|
| `PlaceOrder` | The placed order, priced from the menu |
| `GetOrder` | The order with its lines; `NOT_FOUND` if there's none |

`PlaceOrder` checks the request's shape at the trust boundary: a customer, a restaurant, 1 to 50 lines, quantities
1 to 99, a body under 64 KiB. Failing that is `INVALID_ARGUMENT` (a body over the cap is `RESOURCE_EXHAUSTED`). A
missing restaurant is `NOT_FOUND`, and items the restaurant can't sell are `FAILED_PRECONDITION`, with an
`UnavailableItems` error detail that lists their IDs.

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

- `orders`: customer, restaurant, subtotal in cents, time placed. No foreign key for the customer: it is a
  [Keycloak](keycloak.md) user ID, and those users aren't in this database.
- `order_items`: belongs to one order; the menu item, its name and unit price as copied, and the quantity.
