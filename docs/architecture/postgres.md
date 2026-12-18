# Postgres

The core service's one database. Each domain owns a schema with its name, and only that domain's code queries it
([ADR-0002](../adr/0002-data-access.md)).

| Schema | Owner | Tables |
|---|---|---|
| `catalog` | [Catalog](catalog.md) | `restaurants`, `menu_items` |
| `orders` | [Orders](orders.md) | `orders`, `order_items` |

## Rules the database enforces

- **IDs are UUIDv7,** defaulted by Postgres (`uuidv7()`), or made in Go when the code needs the ID before the
  insert. They sort by creation time, so inserts stay at the right edge of the index and "newest first" needs no
  extra column.
- **Money is integer cents** (`bigint`), never floats.
- **Invariants are constraints:** no empty names, no negative prices, quantities above zero, foreign keys between
  rows. A rule that must hold for every row lives here, so no code path can skip it
  ([ADR-0003](../adr/0003-domain-structure.md)).
- **Order lines copy the menu's name and price** at placement, so editing a menu later doesn't change past orders.

## Migrations

Versioned SQL files in `migrations/`, applied with Atlas. CI replays every file on a fresh Postgres, checks their
checksums and lints them with squawk, which catches changes that would lock a busy table. An integration test then
reads the migrated schema and fails on any `id` or `*_cents` column that breaks the ID and money rules above, and
on any schema holding a table that isn't named for a domain with its own `queries.sql`
([ADR-0002](../adr/0002-data-access.md) §2, §3, §4).
