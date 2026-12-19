# ADR-0002: Data access, domain boundaries and data conventions

- **Status:** Accepted. Amended by ADR-0004, ADR-0006, ADR-0008, ADR-0010
- **Date:** 2026-12-12
- **Deciders:** Jake (owner), with Claude

## Context

The first tables arrive with #15 (restaurants and menu items). They set patterns every later table copies: how Go talks to Postgres, how the core is split into domains, and how IDs and money are stored. The SQL that runs should be the SQL we wrote, so its query plans can be read and explained with `EXPLAIN`.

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
- **2026-12-14:** The Enforcement section moved to `docs/guardrails.md` (ADR-0004, #37).
- **2026-12-16:** Options considered, recorded for the docs site (#23). Taken from this ADR's text and the design note on #15.
    - **An ORM such as ent** (§1). Rejected: schema-first, so it hides the exact SQL the roadmap is about (indexes, row locks, the ledger).
    - **Hand-written pgx only** (§1). Rejected: same SQL, but no compile-time check against the schema, and row scanning kept in step by hand.
    - **One generated `internal/db` package for every table** (§2, #15). Rejected: one package per domain, so each domain's queries and generated code stay its own.
    - **Domains split by actor (a restaurant domain)** (§2, #15). Rejected: split by capability, so restaurant-side jobs go to the domain that owns each one.
    - **go-arch-lint for the import rule** (#15). Rejected then: one more config; depguard in the existing golangci-lint config instead. ADR-0006 later moved the rule to the compiler.
    - **ULID as text, or bigint identity** (§3, #15). Rejected: ULID is 26 bytes and a non-standard type; bigint is guessable, leaks volumes and doesn't work across services.
    - **`numeric(12,2)` for money** (§4, #15). Rejected: integer cents give exact math with no decimal library.
    - **`atlas migrate lint`** (§5). Rejected: it needs a paid account since v0.38; squawk instead.
