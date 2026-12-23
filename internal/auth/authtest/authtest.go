// Package authtest signs access tokens for tests and serves the keys that check them, in Keycloak's place. Only tests
// import it: depguard's test-helpers-only-in-tests rule (ADR-0011).
package authtest

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

// What a valid token names, unless a test changes it.
const (
	Issuer   = "http://keycloak.test/realms/brigade"
	Audience = "brigade-api"
	Subject  = "01938a10-0000-7000-8000-000000001001"
)

// Keycloak serves the public half of its keys, as Keycloak's JWKS endpoint does.
type Keycloak struct {
	// URL is where the keys are: NewVerifier's jwksURL.
	URL string
	// Keys are the keys served now. The first one signs Token's tokens.
	Keys []jose.JSONWebKey
	// Fetches counts how often the keys were fetched.
	Fetches atomic.Int64
}

// Start serves keys, or one new key if there are none, until the test ends.
func Start(t *testing.T, keys ...jose.JSONWebKey) *Keycloak {
	t.Helper()
	if len(keys) == 0 {
		keys = []jose.JSONWebKey{NewKey(t, "a")}
	}
	keycloak := &Keycloak{Keys: keys}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		keycloak.Fetches.Add(1)
		var set jose.JSONWebKeySet
		for _, key := range keycloak.Keys {
			set.Keys = append(set.Keys, key.Public())
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(set); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	keycloak.URL = srv.URL
	return keycloak
}

// Token returns a valid access token with changes on top of its claims, signed with the first key.
func (k *Keycloak) Token(t *testing.T, changes map[string]any) string {
	t.Helper()
	return Sign(t, jose.RS256, k.Keys[0], Claims(changes))
}

// NewKey returns a new signing key with the ID kid.
func NewKey(t *testing.T, kid string) jose.JSONWebKey {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return jose.JSONWebKey{Key: privateKey, KeyID: kid, Algorithm: "RS256", Use: "sig"}
}

// Claims returns a valid customer token's claims, with changes on top.
func Claims(changes map[string]any) map[string]any {
	claims := map[string]any{
		"iss": Issuer, "aud": Audience, "sub": Subject,
		"exp": time.Now().Add(time.Minute).Unix(), "roles": []string{"customer"},
	}
	for name, value := range changes {
		claims[name] = value
	}
	return claims
}

// Sign returns a token with claims, signed by key.
func Sign(t *testing.T, alg jose.SignatureAlgorithm, key any, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}
