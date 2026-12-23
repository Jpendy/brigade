// Package auth checks the access tokens Keycloak issues and says who is calling (ADR-0010). It is shared code: the core
// and the outposts verify tokens the same way. It only verifies: login, passwords and signing are Keycloak's.
package auth

import (
	"context"
	"errors"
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

// HasRole reports whether the caller has the given role.
func (c Caller) HasRole(role Role) bool { return slices.Contains(c.Roles, role) }

// callerKey is the context key for the caller.
type callerKey struct{}

// WithCaller returns a context that carries caller. Only the auth middleware (httpmw.Auth) calls it, once it has
// verified the caller's token; forbidigo bans it elsewhere (ADR-0011).
func WithCaller(ctx context.Context, caller Caller) context.Context {
	return context.WithValue(ctx, callerKey{}, caller)
}

// CallerFrom returns the caller the auth middleware verified. Transports call it and pass the ID on; services never see
// it. An error means the method isn't behind the middleware, or needs no login: a bug here, not a bad request.
func CallerFrom(ctx context.Context) (Caller, error) {
	caller, ok := ctx.Value(callerKey{}).(Caller)
	if !ok {
		return Caller{}, errors.New("no verified caller on the request's context")
	}
	return caller, nil
}

// ErrKeysUnavailable means the identity provider's public keys couldn't be fetched, so the token could be good or bad.
var ErrKeysUnavailable = errors.New("can't fetch the public keys that check access tokens")

// Verifier checks access tokens. Make one at startup and share it, since it caches the public keys.
type Verifier struct {
	issuer string
	keys   oidc.KeySet
	config *oidc.Config
}

// NewVerifier returns a Verifier for tokens from issuer that are meant for audience. It fetches the public keys from
// jwksURL on the first token and again when a token names a key it doesn't have, so the service starts without Keycloak
// and a key rotation needs no restart.
func NewVerifier(ctx context.Context, issuer string, audience string, jwksURL string) *Verifier {
	// go-oidc takes its HTTP client from the context. The default client has no timeout.
	ctx = oidc.ClientContext(ctx, &http.Client{Timeout: 5 * time.Second})
	return &Verifier{issuer: issuer, keys: oidc.NewRemoteKeySet(ctx, jwksURL), config: &oidc.Config{
		// go-oidc names this for ID tokens, but it is the audience check. It also rejects Keycloak's ID tokens, whose
		// audience is the client that logged in.
		ClientID:             audience,
		SupportedSigningAlgs: []string{oidc.RS256}, // Keycloak's default
	}}
}

// fetchErrSaver keeps the cause of a failed key fetch, which go-oidc's verifier flattens to text. Verify makes one per
// token.
type fetchErrSaver struct {
	oidc.KeySet
	err error
}

func (k *fetchErrSaver) VerifySignature(ctx context.Context, token string) ([]byte, error) {
	payload, err := k.KeySet.VerifySignature(ctx, token)
	k.err = errors.Unwrap(err) // RemoteKeySet wraps the cause of a failed fetch and nothing else
	return payload, err
}

// Verify checks rawToken's signature, issuer, audience and expiry, and returns its caller. The error is
// ErrKeysUnavailable if the keys couldn't be fetched; then even a forged token gets it, since nothing can tell.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (Caller, error) {
	keys := &fetchErrSaver{KeySet: v.keys}
	token, err := oidc.NewVerifier(v.issuer, keys, v.config).Verify(ctx, rawToken)
	switch {
	case err != nil && ctx.Err() != nil: // the client left while the keys were being fetched, which is no outage
		return Caller{}, fmt.Errorf("verify access token: %w", ctx.Err())
	case keys.err != nil:
		return Caller{}, fmt.Errorf("%w: %w", ErrKeysUnavailable, keys.err)
	case err != nil:
		return Caller{}, fmt.Errorf("verify access token: %w", err)
	}
	var claims struct {
		Roles []Role `json:"roles"`
	}
	if err := token.Claims(&claims); err != nil {
		return Caller{}, fmt.Errorf("read access token claims: %w", err)
	}
	id, err := uuid.Parse(token.Subject)
	if err != nil {
		return Caller{}, fmt.Errorf("access token subject is not a UUID: %w", err)
	}
	return Caller{ID: id, Roles: claims.Roles}, nil
}
