# Placing an order

`POST /orders`, from request to response. Each layer does only its own job: the transport checks the request's shape,
the [orders](../orders.md) service decides whether the order can be placed and prices it from the
[catalog](../catalog.md), and [Postgres](../postgres.md) holds the invariants
([ADR-0003](../../adr/0003-domain-structure.md)).

```mermaid
sequenceDiagram
    autonumber
    actor C as Customer
    participant H as ordershttp
    participant O as orders.Service
    participant K as catalog.Service
    participant DB as Postgres

    C->>H: POST /orders {customer_id, restaurant_id, items}
    Note over H: Decode (64 KiB max, no unknown fields)<br/>and check shape: 1-50 lines, quantity 1-99
    alt bad body or shape
        H-->>C: 400 and the reason
    end
    H->>O: Place(PlaceOrder)
    O->>K: AvailableItems(restaurant, item IDs)
    K->>DB: restaurant exists?
    alt no such restaurant
        K-->>O: ErrRestaurantNotFound
        O-->>H: ErrRestaurantNotFound
        H-->>C: 404
    end
    K->>DB: the requested items this restaurant sells now
    K-->>O: items with name and price
    Note over O: Price each line from the menu,<br/>never the request. Sum the subtotal.
    alt an item is missing, unavailable or another restaurant's
        O-->>H: UnavailableError{IDs}
        H-->>C: 422 and the item IDs
    end
    O->>DB: BEGIN
    O->>DB: INSERT order, then each line (name and price copied)
    Note over DB: Constraints: quantity > 0, prices >= 0,<br/>foreign keys to the restaurant and items
    O->>DB: COMMIT (or roll back: all or nothing)
    O-->>H: Order
    H-->>C: 201 and the order
```

## What to notice

- **Three kinds of check, three places.** Shape needs no database, so it's checked first and fails fast as a 400. Whether
  the restaurant sells the items needs data, so the service decides it. What must hold for every row is a database
  constraint, so no code path can skip it.
- **Orders reads the menu through catalog's service,** never its tables. Catalog's schema can change without breaking
  orders.
- **The price is copied at placement.** Editing the menu later doesn't change what a past order cost.
