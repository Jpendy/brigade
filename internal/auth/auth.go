// Package auth checks the access tokens Keycloak issues and says who is calling (ADR-0010). It is shared code: the core
// and the outposts verify tokens the same way. It only verifies: login, passwords and signing are Keycloak's.
package auth

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
)

// Role is a kind of user. It doesn't grant access to any particular restaurant or order: the domain that owns the data
// checks that.
type Role string

// The roles, named as in Keycloak's realm (keycloak/brigade-realm.json).
const (
	RoleCustomer   Role = "customer"
	RoleRestaurant Role = "restaurant"
	RoleCourier    Role = "courier"
)

// Caller is who a verified token belongs to.
type Caller struct {
	// ID is the user's ID in Keycloak, the token's sub claim. Domains store it as, for example, customer_id.
	ID uuid.UUID
	// Roles can hold more than one: everyone who signs up is a customer, and a courier can order food too.
	Roles []Role
}

// HasRole reports whether the caller has role r.
func (c Caller) HasRole(r Role) bool { return slices.Contains(c.Roles, r) }

// Verifier checks access tokens. Make one at startup and share it, since it caches the public keys.
type Verifier struct {
	tokens *oidc.IDTokenVerifier
}

// NewVerifier returns a Verifier for tokens from issuer that are meant for audience. It fetches the public keys from
// jwksURL on the first token and again when a token names a key it doesn't have, so the service starts without Keycloak
// and a key rotation needs no restart.
func NewVerifier(ctx context.Context, issuer, audience, jwksURL string) *Verifier {
	// go-oidc takes its HTTP client from the context. The default client has no timeout.
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: 5 * time.Second})
	return &Verifier{tokens: oidc.NewVerifier(issuer, oidc.NewRemoteKeySet(ctx, jwksURL), &oidc.Config{
		// go-oidc names this for ID tokens, but it is the audience check. It also rejects Keycloak's ID tokens, whose
		// audience is the client that logged in.
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256}, // Keycloak's default
	})}
}

// Verify checks the token's signature, issuer, audience and expiry, and returns its caller.
func (v *Verifier) Verify(ctx context.Context, token string) (Caller, error) {
	t, err := v.tokens.Verify(ctx, token)
	if err != nil {
		return Caller{}, fmt.Errorf("verify access token: %w", err)
	}
	var claims struct {
		Roles []Role `json:"roles"`
	}
	if err := t.Claims(&claims); err != nil {
		return Caller{}, fmt.Errorf("read access token claims: %w", err)
	}
	id, err := uuid.Parse(t.Subject)
	if err != nil {
		return Caller{}, fmt.Errorf("access token subject is not a UUID: %w", err)
	}
	return Caller{ID: id, Roles: claims.Roles}, nil
}
