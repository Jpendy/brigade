-- Orders domain: orders customers place and the lines in them (ADR-0002).
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

CREATE SCHEMA orders;

CREATE TABLE orders.orders (
    id             uuid        PRIMARY KEY DEFAULT uuidv7(),
    -- No foreign key yet: there is no customers table until auth (JWT) lands.
    customer_id    uuid        NOT NULL,
    restaurant_id  uuid        NOT NULL REFERENCES catalog.restaurants (id),
    -- Computed once at placement and never recomputed: the order is a record of what was charged.
    -- Phase 2 adds fees, tax, tip and total_cents next to it.
    subtotal_cents bigint      NOT NULL CHECK (subtotal_cents >= 0),
    created_at     timestamptz NOT NULL DEFAULT now()
);

-- A customer's orders, newest first: id is UUIDv7, so it sorts by creation time (R1, W6).
CREATE INDEX orders_customer_id_idx ON orders.orders (customer_id, id);

CREATE TABLE orders.order_items (
    id               uuid    PRIMARY KEY DEFAULT uuidv7(),
    order_id         uuid    NOT NULL REFERENCES orders.orders (id),
    menu_item_id     uuid    NOT NULL REFERENCES catalog.menu_items (id),
    -- Name and price are copied from the menu at order time, so later menu edits don't change past orders.
    name             text    NOT NULL CHECK (name <> ''),
    unit_price_cents bigint  NOT NULL CHECK (unit_price_cents >= 0),
    quantity         bigint  NOT NULL CHECK (quantity > 0)
);

CREATE INDEX order_items_order_id_idx ON orders.order_items (order_id);
