# Components

Level 3: inside the core service. Each domain is a folder under `internal/` with the same three layers, each its own
Go package, so the compiler enforces the boundaries between them
([ADR-0003](../adr/0003-domain-structure.md), [ADR-0006](../adr/0006-language-native-guardrails.md)). Click a domain
to open its page.

```mermaid
flowchart TB
    customer(["Customer"])

    subgraph core["Core service (cmd/brigade)"]
        main["main<br/><small>Wiring, middleware chain and health checks</small>"]

        subgraph catalog["Catalog domain"]
            cathttp["cataloghttp<br/><small>Transport</small>"]
            catsvc["catalog<br/><small>Service</small>"]
            catdb["catalogdb<br/><small>Repository (sqlc)</small>"]
        end

        subgraph orders["Orders domain"]
            ordhttp["ordershttp<br/><small>Transport</small>"]
            ordsvc["orders<br/><small>Service</small>"]
            orddb["ordersdb<br/><small>Repository (sqlc)</small>"]
        end
    end

    db[("Postgres<br/><small>catalog and orders schemas</small>")]

    customer -- "gRPC or JSON" --> cathttp
    customer -- "gRPC or JSON" --> ordhttp
    main -. "builds and registers" .-> cathttp
    main -. "builds and registers" .-> ordhttp
    cathttp --> catsvc --> catdb
    ordhttp --> ordsvc --> orddb
    ordsvc -- "AvailableItems: prices the order" --> catsvc
    catdb -- "catalog schema" --> db
    orddb -- "orders schema" --> db

    click cathttp "../catalog/" "Catalog domain"
    click catsvc "../catalog/" "Catalog domain"
    click catdb "../catalog/" "Catalog domain"
    click ordhttp "../orders/" "Orders domain"
    click ordsvc "../orders/" "Orders domain"
    click orddb "../orders/" "Orders domain"
    click main "../core-service/" "Core service"
    click db "../postgres/" "Postgres"
    click customer "../people/#customer" "Customer"

    classDef person fill:#08427b,stroke:#052e56,color:#fff
    classDef component fill:#3a6fa8,stroke:#2a5180,color:#fff
    classDef store fill:#2a5f97,stroke:#1d4570,color:#fff
    class customer person
    class main,cathttp,catsvc,catdb,ordhttp,ordsvc,orddb component
    class db store
```

## Domains

| Domain | Owns | Page |
|---|---|---|
| `catalog` | Restaurants and their menus | [Catalog](catalog.md) |
| `orders` | Orders customers place and the lines in them | [Orders](orders.md) |

## The layers

Every domain `<d>` has the same shape. Where a given rule belongs is in [ADR-0003](../adr/0003-domain-structure.md).

| Layer | Package | Holds | Can't |
|---|---|---|---|
| Transport | `internal/<d>/<d>http` | The Connect handler: shape checks, converting proto messages, error codes, `Register` | Reach the database: it sees only the service's exported API |
| Service | `internal/<d>` | Business rules, transactions, domain types and errors | Import HTTP or JSON packages, or the generated proto code |
| Repository | `internal/<d>/internal/<d>db` | sqlc's generated queries, nothing hand-written | Be imported from outside its domain (Go's `internal/` rule) |

**Between domains,** one service calls another's exported methods, never its tables: orders prices a line by calling
`catalog.Service.AvailableItems`. Each domain's exported API is pinned in `internal/archtest/api/<d>.txt`, so a newly
exported name shows up in review.

**Shared packages** sit beside the domains: `gen` holds the Go generated from `proto/`, and each domain's transport
imports only its own; `connecterr` turns an unexpected error into a bare "internal error" for every transport
([ADR-0008](../adr/0008-api-contract.md)); `httpjson` writes the health checks' JSON;
`httpmw` holds the middleware chain `main` wraps around every route, the auth check around the API
([ADR-0011](../adr/0011-auth-decisions.md)), and the log handler that adds the request ID;
`auth` verifies access tokens and says who is calling ([ADR-0010](../adr/0010-identity-provider.md));
`config` reads the service's settings once at startup ([ADR-0007](../adr/0007-middleware-config-logging.md)).
