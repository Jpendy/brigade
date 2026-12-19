# Brigade roadmap: food delivery × system design pairs

Living document, started 2026-12-11; ratings are revisited at the start of each phase. The standard scaling and reliability problems, each with its usual fix, rated for whether a food delivery platform actually needs it:

- **Core**: delivery forces it naturally. We build it.
- **Stretch**: fits, but only if we want more depth later.
- **Skip**: no honest reason for it here.

Method for each Core pair ("earn every pattern"): show the problem (load test or fault) → build the fix → measure before and after → write an ADR → add a guardrail where one fits. The small items (an index, an LRU setting, k8s DNS) just get a line in an ADR, not the full treatment.

IDs are a bucket letter plus a row number (T3 = Traffic, row 3).

---

## Rating by bucket

### Traffic
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| T1 | One server can't keep up | Core | Simulator pushes order load. Run several stateless pods. |
| T2 | Sessions stored in server memory | Core | Login tokens (JWT) from Keycloak for customers, restaurants and couriers (ADR-0010) |
| T3 | The load balancer can fail | Skip | Kubernetes handles it. Mention it in an ADR. |
| T4 | Traffic spikes | Core | Friday 6 pm rush. Autoscale on CPU and queue depth. |
| T5 | One client floods the API | Core | Rate limit at the gateway, per user and per courier device |
| T6 | Users far away get slow responses | Stretch | A CDN for images yes. Multiple regions no. |
| T7 | Every service repeats auth and limits | Core | One API gateway in front |
| T8 | Deploys take the site down | Core | Rolling deploys, then canary |
| T9 | Huge planned event | Stretch | "Free delivery hour" promo with a waiting room |

### Reads
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| R1 | Slow query on a big table | Core | Orders by customer, by restaurant, by status |
| R2 | Same data read again and again | Core | Menus cached (cache-aside) |
| R3 | One database can't handle the reads | Core | A Postgres read replica for browsing |
| R4 | Saved change missing after reload | Core | Customer places an order, and the tracking page must show it |
| R5 | Cache stampede | Core | A popular restaurant's menu expires at dinner rush |
| R6 | Lookups for missing keys | Stretch | Bots probing restaurant IDs that don't exist |
| R7 | Cache is full | Core (small) | Redis LRU setting |
| R8 | Cache and database disagree | Core | Restaurant marks an item sold out, so its cache key must clear |
| R9 | Expensive join on every load | Core | Tracking page read model (order + restaurant + courier) |
| R10 | Deep pages are slow | Core | Order history, a restaurant's order feed |
| R11 | N+1 queries | Core | GraphQL BFF with DataLoader |
| R12 | App servers busy serving files | Core | Menu photos in object storage plus a CDN |
| R13 | Reads and writes need different models | Stretch | Restaurant analytics as a CQRS read side |
| R14 | One extremely hot key | Stretch | A restaurant that goes viral |

### Writes
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| W1 | Too many writes for one database | Stretch | Shard location data by city |
| W2 | Hot shard | Stretch | One huge city |
| W3 | Adding nodes reshuffles all data | Stretch | Partitioning location intake |
| W4 | Slow work inside the request | Core | Receipts and notifications go to a queue |
| W5 | Flood of tiny writes | **Core (signature)** | Courier GPS pings every few seconds × thousands of couriers |
| W6 | Unique IDs from many servers | Core (small) | IDs that sort by time: UUIDv7 (ADR-0002) |
| W7 | Write-heavy workload | Stretch | Location history in an LSM-tree store |
| W8 | Several write leaders | Skip | |
| W9 | Large uploads | Core | Menu photos and proof-of-delivery photos via pre-signed URLs |

### Storage
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| D1 | Relational data with transactions | Core | Postgres for orders, menus, ledger |
| D2 | Key-value lookups at scale | Core | Redis for each courier's current position |
| D3 | Large files | Core | Same as R12 |
| D4 | Text search | Core | Restaurant and dish search that tolerates typos |
| D5 | Time-stamped data piles up | Core | Location history partitioned by time |
| D6 | A table that grows forever | Core | Drop old location partitions |
| D7 | Reports slow down the live DB | Stretch | Restaurant earnings dashboard |
| D8 | Highly connected data | Skip | |
| D9 | A dead disk loses data | Core | Backups plus a **tested restore drill** |
| D10 | Same file uploaded many times | Skip | |
| D11 | Schema change on a live table | Core | Expand/contract, enforced by migration lint (guardrail) |

### Correctness
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| C1 | Check-then-write race | **Core (signature)** | Two couriers accept the same order, and exactly one wins |
| C2 | Last save silently wins | Core | Menu edits, order status changes |
| C3 | Double submit or retry | Core | Checkout with an idempotency key (no double charge) |
| C4 | One action spans services | **Core (signature)** | Order saga: authorize payment → restaurant accepts → dispatch; undo = refund |
| C5 | Save plus publish, crash in between | Core | Outbox for order events |
| C6 | Only one worker may run | Core | Dispatch loop per zone runs once (lock or leader) |
| C7 | Network split (CAP) | Core (ADR) | Money is correct-first. The live map is available-first. |
| C8 | Quorum | Skip | Handled by the managed stores |
| C9 | Conflicting writes | Skip | |
| C10 | Out-of-order messages | Core | Partition order events by order ID, pings by courier ID |
| C11 | Oversold stock | Core | Limited daily specials, and a cap on a restaurant's orders per hour |
| C12 | Exactly once | Core | At-least-once delivery plus idempotent consumers |

### Failure
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| F1 | Single point of failure | Core | At least 2 replicas, pod disruption budgets |
| F2 | Primary DB dies | Stretch | Postgres operator failover drill |
| F3 | Slow downstream service | Core | Fake payment provider and ETA service, with timeouts and circuit breakers |
| F4 | Brief failures | Core | Retries with backoff and jitter |
| F5 | One dependency hogs every connection | Core | Separate pools for payments and maps (bulkheads) |
| F6 | Overload | Core | At rush hour, keep checkout working and shed the less important work |
| F7 | Non-critical service is down | Core | ETA service down → show a default estimate |
| F8 | Nobody can tell what's broken | **Core (early)** | OpenTelemetry, Prometheus, Grafana, SLOs. The measuring tools for every pair. |
| F9 | A whole region goes down | Skip | |
| F10 | A bad message blocks the queue | Core | Dead-letter queue |
| F11 | Too many DB connections | Core | PgBouncer |
| F12 | A bad deploy | Core | Canary, feature flags, rollback |

### Async
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| Q1 | Producers outrun consumers | Core | Scale workers on queue depth |
| Q2 | One event, many reactions | Core | Order placed → notify, dispatch, analytics |
| Q3 | Replayable events | Core | Kafka |
| Q4 | Jobs that take minutes | Stretch | Restaurant monthly statement |
| Q5 | A scheduled job must run once | Core | Nightly payouts and reconciliation |
| Q6 | A process must survive crashes halfway | Core | Order lifecycle state machine (Temporal is a stretch) |
| Q7 | Crunching a huge dataset | Stretch | Live demand heat map per zone (streaming) |
| Q8 | Others need row changes | Stretch | CDC feeding the search index (pairs with D4) |
| Q9 | A worker crashes mid-job | Core | Acknowledge after the work is done |

### Realtime and APIs
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| N1 | Server must push updates | Core | Live order status and the courier on a map |
| N2 | WebSocket users on different servers | Core | Redis pub/sub between socket servers |
| N3 | Presence | Core | Courier online/offline heartbeats |
| N4 | Another company needs your events | Core | Payment provider webhooks in, restaurant POS webhooks out |
| N5 | Internal calls loose and slow | Core | Core ↔ dispatch over gRPC |
| N6 | Clients need different data shapes | Core | GraphQL BFF |
| N7 | Services finding each other | Core (small) | Kubernetes DNS |
| N8 | Offline mobile users | Stretch | Courier app queues pings and photos when signal drops |

### Special patterns
| ID | Problem | Verdict | Delivery version |
|---|---|---|---|
| S1 | Feed fan-out | Skip | |
| S2 | Leaderboard / top K | Stretch | Top restaurants per zone |
| S3 | Unique visitors | Stretch | Unique viewers of a restaurant page |
| S4 | Bloom filter | Skip | Covered by R6 |
| S5 | Autocomplete | Stretch | Dish search typeahead |
| S6 | Nearby search | **Core (signature)** | Geohash: nearby restaurants, nearest available couriers |
| S7 | Short codes | Stretch | Pickup codes and share-tracking links |
| S8 | Video | Skip | |
| S9 | Several editors at once | Stretch | Group order: shared cart |
| S10 | Money never lost | **Core (signature)** | Double-entry ledger: customer payment split between restaurant, courier, tip and platform fee, then payouts |
| S11 | Search across shards | Stretch | Only if W1 happens |

**Totals:** about 63 Core (around 10 of them small), 26 Stretch, 12 Skip.

---

## Build phases (draft)

Each phase opens with a problem the simulator or a fault can show. A phase ends when its GitHub milestone closes, and the milestone's last ticket is a brigade-audit `full` run (ADR-0005 §1).

0. **First slice.** Go core + Postgres: browse a menu, place an order. Indexes, DB constraints, time-sorted IDs. Login tokens, moved ahead of phase 1 to have auth in while the app is thin. (D1, R1, W6, T2)
1. **Make it measurable.** OpenTelemetry + Grafana, simulator v1, run on a local Kubernetes cluster with stateless pods. (F8, T1, N7)
2. **Money.** Checkout with idempotency keys, the double-entry ledger, a fake payment provider with timeouts, retries and a circuit breaker, webhooks in. (C3, S10, F3, F4, N4)
3. **Order lifecycle and events.** State machine, optimistic locking, outbox, Kafka, idempotent consumers, DLQ, ordering by key, async notifications. (Q6, C2, C5, Q2, Q3, C12, Q9, F10, C10, W4)
4. **Couriers and dispatch (first outpost).** gRPC, the location flood, Redis positions, geohash, presence, the accept race, expiring offers, one dispatcher per zone, the order saga, time-partitioned history. (N5, W5, D2, S6, N3, C1, C6, C4, D5, D6)
5. **Live tracking.** The BFF (GraphQL with DataLoader if that style is chosen; the style is open, see `CLAUDE.md`), WebSockets across servers, the tracking read model, read-your-writes. (N6, R11, N1, N2, R9, R4)
6. **Dinner-rush browsing.** Menu cache (stampede, invalidation, LRU), read replica, search, cursor pagination, photos via pre-signed upload plus CDN. (R2, R5, R7, R8, R3, D4, R10, R12, W9)
7. **Surviving the rush.** Gateway plus rate limits, autoscaling, load shedding, bulkheads, graceful degradation, PgBouncer, the specials oversell. (T7, T5, T4, Q1, F6, F5, F7, F11, C11)
8. **Operating it.** Canary, flags and rollback, expand/contract migrations, two of everything, a restore drill, nightly payouts and reconciliation, the CAP ADR. (T8, F12, D11, F1, D9, Q5, C7)

Tooling: real enterprise tools, each added in the phase that needs it. Draft order:
- **Day one:** Docker + Compose, GitHub Actions, golangci-lint, Atlas migrations (apply and validate) + squawk (migration lint; Atlas lint needs a paid account since v0.38), sqlc (typed queries, `sqlc diff` in CI), depguard architecture rules (ADR-0002), Taskfile, mise (one pinned version per tool, local and CI)
- **P0:** buf + Connect, the protobuf API contract (ADR-0008, #25)
- **P0:** govulncheck, Renovate dependency updates and the supply-chain repo settings (ADR-0009, #26)
- **P0:** Keycloak, the identity provider (ADR-0010, #22)
- **P1:** kind, Helm + Kustomize, Tilt, Envoy Gateway on the Gateway API (not ingress-nginx, retired in 2026), Prometheus/Grafana/Tempo/Loki, k6
- **P2:** Stripe test mode + Connect, SOPS or External Secrets, mutation testing (with the ledger)
- **P3:** Kafka (Strimzi) + Apicurio
- **P4:** Redis/Valkey
- **P5:** the BFF on Connect-ES clients; its own API style is open (GraphQL Yoga or Apollo + graphql-inspector or Hive, tRPC, or REST)
- **P6:** CloudNativePG, OpenSearch, S3-compatible store
- **P7:** HPA + KEDA, PgBouncer
- **P8:** Argo CD, Argo Rollouts, OpenFeature

### Environments (decided)
The app depends only on Kubernetes, the S3 API and Postgres, so only the infra layer differs per cloud, with one Terraform folder per cloud. Images are multi-arch (arm64 + amd64).

Parity: the same images and manifests in both places, with small per-environment overrides.
- **Local:** kind on Docker Desktop (WSL2). Machine: 32 GB RAM, Ryzen 9 9900X 12C/24T, 793 GB free, so the whole stack fits. WSL2 (Ubuntu) and Docker Desktop 4.102 were installed 2026-12-11.
- **AWS (us-west-2):** EKS built by Terraform, RDS Postgres, S3 + CloudFront, ECR, Secrets Manager + External Secrets, GitHub Actions → AWS via OIDC, Envoy Gateway behind an NLB, cert-manager on a subdomain of pendergraftsoftware.com, Karpenter in P7. Kafka and Redis run in the cluster (MSK is too expensive).
- **Cost:** about $250–400/mo if always on. Plan: ephemeral, `terraform apply` for a session and `destroy` after. Budget alarm on day one.
- **When (proposed):** the first slice goes to AWS at the end of P1 (walking skeleton), then a redeploy at each phase milestone.
- **Always-on demo:** a live link on Oracle Cloud Always Free (OKE, ARM, 4 CPU / 24 GB, $0). Fallback: Hetzner + k3s (~$20–40/mo). AWS stays ephemeral as the enterprise proof. The free tier runs a slimmer stack (small OpenSearch, or Postgres full-text).
- **AWS account setup first:** root MFA, an IAM Identity Center admin, a budget alarm, maybe a separate account for the project.

Guardrails grow alongside: each new boundary gets its contract check (ADR-0001, section 2).

---

## Name: **Brigade** (chosen 2026-12-11)

Ideas considered:
Kitchen words, no real delivery brands:
- **Expo**: the expeditor, the kitchen role that coordinates every order to the pass. Closest fit for a dispatch system.
- **Brigade**: the kitchen brigade system. Good fit for a citadel plus its outposts.
- **Mise**: mise en place, "everything in its place."
- **Runner**: a food runner.
- **Forkline**
- **Dumbwaiter**
