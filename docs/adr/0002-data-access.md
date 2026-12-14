# ADR-0002: Data access, domain boundaries and data conventions

- **Status:** Accepted
- **Date:** 2026-12-12
- **Deciders:** Jake (owner), with Claude

## Context

The first tables arrive with #15 (restaurants and menu items). They set patterns every later table copies: how Go talks to Postgres, how the core is split into domains, and how IDs and money are stored. Brigade is a showcase about system design, so the SQL that runs should be the SQL we wrote and can explain with `EXPLAIN`.

## Decision

### 1. pgx + sqlc, SQL-first
- **pgx** is the Postgres driver, used directly (not through `database/sql`), with a `pgxpool.Pool` opened in `main`.
- **sqlc** generates typed Go from hand-written SQL. A query that doesn't match the schema fails at generate time, and `task lint` runs `sqlc diff`, so CI fails if the generated code is stale.
- **Rejected: an ORM such as ent.** ent is schema-first: Go defines the schema and builds the queries. That hides the exact SQL, and much of the roadmap is about exact SQL: indexes (R1), row locks (C1), the ledger (S10).
- **Rejected: hand-written pgx only.** Same SQL, but without the compile-time check against the schema, and with row scanning to keep in step by hand.

**Known limits and the workarounds we use:**
- `sqlc.embed()` on the nullable side of a LEFT JOIN generates non-null fields and fails to scan (sqlc-dev/sqlc#2997, open). List the columns instead; sqlc marks LEFT JOIN columns as nullable.
- Dynamic queries (runtime filters and sort orders) are awkward in sqlc. Write one query per case; if that gets painful, use a query builder (squirrel) for just those queries.

### 2. Domains, schemas and the import rule
- The core is split by **capability, not by actor**. Each domain is a package under `internal/` that owns its Postgres **schema**, its `queries.sql` and its generated db package. The first is `catalog` (what customers browse and buy: restaurants and menu items). Restaurant-side work that isn't browsing goes to the domain that owns that job: accepting orders to `orders`, payouts to `ledger`, accounts to `identity`.
- Only the owning domain may import its generated db package; other domains call the owning domain's Go functions.
- Cross-schema foreign keys are allowed while domains share one database.

### 3. IDs
- **UUIDv7 in a native `uuid` column**, default `uuidv7()` (built into Postgres 18). Time-sorted like ULID, so inserts stay at the right edge of the B-tree index (W6), at 16 bytes and a standard type. The app can generate one in Go (`uuid.NewV7`) when it needs the ID before the insert.
- In Go, IDs are `github.com/google/uuid.UUID` (an sqlc override), so pgx types stay out of domain functions.
- Rejected: ULID as text (26 bytes, non-standard type) and bigint identity (guessable, leaks volumes, doesn't work across services).

### 4. Money
- **Integer minor units:** `price_cents bigint` with a `CHECK (>= 0)`, `int64` in Go, an integer `price_cents` in JSON. Exact math, no floats, no decimal library. One currency for now. The ledger uses the same convention.

### 5. Migrations
- Every migration starts with `SET LOCAL lock_timeout` and `SET LOCAL statement_timeout`, so a migration that can't get its lock fails fast instead of stalling the queries queued behind it. Atlas runs each file in a transaction, so `SET LOCAL` covers just that file. Squawk enforces it before any statement that locks an existing table; a migration that only creates new tables passes without it, but the convention still applies.
- Squawk, not `atlas migrate lint`, lints migrations: Atlas lint needs a paid account since v0.38.

### Enforcement
- **Enforced in CI:** pgx only, with no `database/sql` or ORM (§1, depguard `pgx-only`); generated code matches the SQL (§1, `sqlc diff`); the db-package import rule (§2, depguard, one rule per domain); migration timeouts (§5, squawk).
- **Not enforced:** cross-schema SQL (§2): sqlc reads the whole schema, so another domain's SQL could still name `catalog.*` tables. The schema prefix makes that visible in review; a check arrives with the first outpost (phase 4), when a domain may move to its own database. UUIDv7 `uuid` IDs (§3) and `bigint` cents with a `CHECK` (§4): review, until a schema-convention check against the migrated database lands (#32). `int64` `price_cents` in JSON (§4) and Go IDs as `uuid.UUID` outside generated code (§3): review.

## Consequences

**Positive**
- The SQL we design is the SQL that runs, checked against the schema at generate time.
- Domain boundaries are visible in both Go imports and SQL names, and the import side is enforced by CI.
- IDs and money have one convention each, before the tables that depend on them most (orders, ledger).

**Negative**
- Each new domain needs a depguard rule and an sqlc block.
- Table ownership across domains is a convention until phase 4.
- Some queries need workarounds (listed columns instead of `sqlc.embed`, one query per filter combination).

## Amendments

- **2026-12-13:** The one currency is USD, with no currency column until a second currency is needed. Orders store `subtotal_cents`, computed once at placement as a snapshot of what was charged, not recomputed from the lines (#19).
- **2026-12-13:** What goes inside a domain (transport, service and repository layers, the types of each, and where each kind of rule lives) is ADR-0003. §2 still sets the boundary between domains (#19).
- **2026-12-13:** A new Enforcement section lists which rules CI checks and which are review-only, with the ticket that will check each (ADR-0001 §2). The wiring sentence in §2 is removed: ADR-0003 §5 owns wiring, and the two had drifted apart (#29).
