# Calling the API

How the core decides whether to let a request in, before any domain sees it
([ADR-0011](../../adr/0011-auth-decisions.md)). Getting the access token is [logging in](log-in.md).

```mermaid
sequenceDiagram
    autonumber
    actor C as Client
    participant A as httpmw.Auth
    participant V as auth.Verifier
    participant K as Keycloak
    participant H as Transport
    participant S as Service

    C->>A: Call a method, with an access token
    Note over A: Look up the method's decision
    alt no such method
        A-->>C: 404
    else the method needs no login
        A->>H: The request, without a caller
    else the method lists roles
        A->>V: Verify(token)
        opt the token names a key it doesn't have
            V->>K: Fetch the public keys
        end
        alt the keys can't be fetched
            A-->>C: UNAVAILABLE
        else no token, or a bad one
            A-->>C: UNAUTHENTICATED
        else none of the allowed roles
            A-->>C: PERMISSION_DENIED
        end
        A->>H: The request, with the caller (ID and roles)
    end
    H->>S: The call, with the caller's ID as a parameter
    Note over S: Only the caller's own data,<br/>otherwise NOT_FOUND
```

## Who may call what

The decision sits beside each method in its `.proto` file, and each domain's page lists them
([catalog](../catalog.md#api), [orders](../orders.md#api)). The core doesn't start if one is missing.

## What to notice

- **Roles and ownership are checked in different places.** The middleware knows what kind of user is calling. Only the
  service knows whose order it is.
- **A Keycloak outage isn't a bad token.** The client gets `UNAVAILABLE` and can try again, instead of logging the user
  out. Tokens signed with a key the core already has keep working.
