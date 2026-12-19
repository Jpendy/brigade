# ADR-0010: Login through Keycloak, and tokens any service can verify

- **Status:** Accepted
- **Date:** 2026-12-19
- **Deciders:** Jake (owner), with Claude

## Context

Orders trust a customer ID the request names itself. Customers, restaurants and couriers need to log in, and the core, the later outposts and the gateway each need to know who is calling without asking a central service on every request. #22 first planned an identity domain of our own, with passwords, refresh tokens and signing keys. A fresh agent reviewed that design, and the owner then questioned building it at all.

## Decision

### 1. An identity provider owns login
Keycloak owns sign-up, login, passwords, sessions, refresh tokens, logout, and signing keys with their rotation. Brigade has no identity domain, no accounts table and no password. **This amends ADR-0002 §2:** accounts belong to Keycloak, not an `identity` domain. Clients log in with OpenID Connect (OIDC), the standard login protocol: the authorization code flow with PKCE.

### 2. Services verify tokens themselves
- An access token is a JWT that Keycloak signs (RS256, its default). It lasts 5 minutes, because it can't be revoked.
- It carries an ID and roles, not a name or email. Anyone holding a token can read it, even after it expires, so one that reaches a log would leave personal data there. When an app needs to show the user's name, the realm will add it to the ID token only, which is meant for the app.
- `internal/auth`'s `Verifier` checks the signature, issuer, audience (`brigade-api`) and expiry, and returns the `Caller`: an ID and roles. The core and the outposts share it. It uses `coreos/go-oidc`, which caches Keycloak's public keys and fetches them again when a token names a key it doesn't have, so key rotation needs no restart.
- The issuer, audience and key URL come from `internal/config` (ADR-0007 §2).

### 3. Keycloak's user ID is the customer ID
The token's `sub` claim is a UUID, and domains store it directly, for example as `orders.customer_id`. It has no foreign key, since Keycloak's users aren't in our database. It is Keycloak's to generate, so ADR-0002 §3's UUIDv7 default doesn't apply to it.

### 4. Roles say what kind of user someone is, not what they can access
- The roles are `customer`, `restaurant` and `courier`. Everyone who signs up is a customer. An admin assigns the other two. A caller can have more than one, since a courier can order food too.
- A role never grants access to a particular restaurant or order. The domain that owns the data checks that, in its service (ADR-0003 §3).
- The realm puts the roles in a plain `roles` claim, so the verifier doesn't depend on Keycloak's own claim layout.

### 5. The realm is a file in the repo
`keycloak/brigade-realm.json` holds the roles, the clients, the token settings and three demo users. `task up` imports it, and an integration test runs the same file in a real Keycloak and verifies its tokens. It is for local use and tests only: it has demo passwords, and a client with password login (`brigade-local`) for `task token`. The deploy phase needs its own realm without either.

## Options considered
- **Our own identity domain:** argon2id passwords, JWTs signed by the core, rotating refresh tokens. Rejected: password storage, resets, MFA and account recovery are risky to own and don't set a delivery platform apart, so most companies starting today buy or host this part.
- **Auth0 or Okta.** Rejected: hosted, so anyone cloning the repo would need an account, and local runs and tests would depend on an outside service.
- **Amazon Cognito.** Rejected for now: it doesn't run locally, and the project has no AWS environment yet. Its tokens also lay out roles and audience differently.
- **A relationship-based permission service (SpiceDB, OpenFGA).** Rejected for now: the rules are one step ("this order is yours") over data already in our tables. Reconsidered if restaurants get nested organizations, such as chains with regions and managers.
- **Asking Keycloak about each token (introspection).** Rejected: a network call on every request, in exchange for revoking a token within its last 5 minutes.

## Consequences

**Positive**
- No password or signing key is ever in Brigade's code, database or config.
- A new service verifies callers with three settings and no shared secret.
- The identity provider can be replaced: services depend on OIDC and one `roles` claim.

**Negative**
- Another service to run, heavier than the core itself. While it is down nobody can log in, and a copy of the core that hasn't fetched the keys yet can't verify tokens.
- A revoked user or role keeps working until the access token expires, up to 5 minutes.
- User IDs belong to the provider, so replacing it means keeping or mapping the IDs.
- Keycloak's local data lives in its container: `task down` deletes users who signed up.
