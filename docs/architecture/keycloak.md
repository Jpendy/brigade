# Keycloak

The identity provider: it owns sign-up, login, passwords, refresh tokens and the keys that sign access tokens. Brigade
only verifies the tokens ([ADR-0010](../adr/0010-identity-provider.md)). How a login moves through the pieces is in
[logging in](flows/log-in.md).

## The realm

A realm is Keycloak's unit of setup: one set of users, roles and clients. Brigade's is `keycloak/brigade-realm.json`.

| Part | What it holds |
|---|---|
| Roles | `customer` (everyone who signs up), `restaurant` and `courier` (assigned by an admin) |
| `brigade-web` | The client for the web app: authorization code flow with PKCE |
| `brigade-local` | A local-only client with password login, for `task token` and the tests |
| Demo users | `customer@`, `restaurant@` and `courier@brigade.example`, password `brigade-local-demo` |

Access tokens last 5 minutes and carry the user's ID and roles, not their name or email. Each refresh token works once, and passwords need at least 15 characters.

## Run it locally

`task up` starts it at <http://localhost:8081> (admin console login: `admin` / `admin`) and imports the realm.
`task token` prints a demo customer's access token, and `task token ROLE=courier` a courier's.

Its data lives inside the container. After changing the realm file, run `task down` and `task up` to import it again;
this also deletes any users who signed up.
