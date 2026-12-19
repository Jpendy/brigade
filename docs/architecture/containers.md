# Containers

Level 2: inside Brigade, the things that run. Click a box to open its page.

```mermaid
flowchart TB
    customer(["Customer"])

    subgraph brigade["Brigade"]
        core["Core service<br/><small>Go, cmd/brigade<br/>Orders and menus over gRPC and JSON (Connect)</small>"]
        db[("Postgres<br/><small>One schema per domain</small>")]
        keycloak["Keycloak<br/><small>Login, users and tokens</small>"]
    end

    customer -- "gRPC or JSON over HTTPS" --> core
    core -- "SQL (pgx)" --> db
    customer -- "Logs in (OpenID Connect)" --> keycloak
    core -. "Public keys, to verify tokens (next: #84)" .-> keycloak

    click customer "../people/#customer" "Customer"
    click core "../core-service/" "Core service"
    click db "../postgres/" "Postgres"
    click keycloak "../keycloak/" "Keycloak"

    classDef person fill:#08427b,stroke:#052e56,color:#fff
    classDef container fill:#2a5f97,stroke:#1d4570,color:#fff
    class customer person
    class core,db,keycloak container
```

| Box | Page |
|---|---|
| Customer | [People](people.md#customer) |
| Core service | [Core service](core-service.md) |
| Postgres | [Postgres](postgres.md) |
| Keycloak | [Keycloak](keycloak.md) |

The core is a citadel: one service holds the domains that need strong consistency with each other. Outposts, smaller
services for dispatch and location intake, join it when the [roadmap](../roadmap.md) reaches them.
