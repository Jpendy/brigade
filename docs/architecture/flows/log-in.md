# Logging in

OpenID Connect's authorization code flow with PKCE. The password only ever goes to [Keycloak](../keycloak.md), and the
service verifies the token without calling Keycloak on each request
([ADR-0010](../../adr/0010-identity-provider.md)).

The verifier exists; putting it in front of the API's methods is the next step (#84). There is no web app yet: locally,
`task token` gets a token directly.

```mermaid
sequenceDiagram
    autonumber
    actor U as User
    participant A as Web app (later)
    participant K as Keycloak
    participant V as auth.Verifier

    U->>A: Log in
    Note over A: Make a random verifier,<br/>keep it, and hash it
    A->>K: Redirect to the login page, with the hash
    U->>K: Email and password
    K-->>A: Redirect back with a one-time code
    A->>K: The code and the verifier
    Note over K: The verifier must match the hash,<br/>so a stolen code is useless
    K-->>A: Access token (5 minutes) and refresh token

    A->>V: API call with the access token
    opt the token names a key it doesn't have
        V->>K: Fetch the public keys
        K-->>V: Public keys (kept in memory)
    end
    Note over V: Check signature, issuer,<br/>audience and expiry
    V-->>A: Caller (ID and roles), or the token is rejected

    A->>K: Refresh token, when the access token expires
    K-->>A: A new pair, and the old refresh token stops working
```

## What to notice

- **The service holds no secret.** It verifies with public keys, so a leak of its config can't forge a token.
- **Key rotation needs no restart.** Keycloak publishes the new key, and the verifier fetches it the first time a token
  names it.
- **A refresh token works once.** An app must do one refresh at a time, or the second one fails and the user logs in
  again.
