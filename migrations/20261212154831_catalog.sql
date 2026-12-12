-- Catalog domain: what customers can browse and buy (ADR-0002).
-- Every migration starts with these timeouts, so a blocked lock fails fast
-- instead of stalling the queries queued behind it.
SET LOCAL lock_timeout = '5s';
SET LOCAL statement_timeout = '30s';

CREATE SCHEMA catalog;

CREATE TABLE catalog.restaurants (
    id         uuid        PRIMARY KEY DEFAULT uuidv7(),
    name       text        NOT NULL CHECK (name <> ''),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE catalog.menu_items (
    id            uuid        PRIMARY KEY DEFAULT uuidv7(),
    restaurant_id uuid        NOT NULL REFERENCES catalog.restaurants (id),
    name          text        NOT NULL CHECK (name <> ''),
    description   text        NOT NULL DEFAULT '',
    price_cents   bigint      NOT NULL CHECK (price_cents >= 0),
    available     boolean     NOT NULL DEFAULT true,
    created_at    timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX menu_items_restaurant_id_idx ON catalog.menu_items (restaurant_id);
