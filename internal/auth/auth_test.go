package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

const (
	testIssuer   = "http://keycloak.test/realms/brigade"
	testAudience = "brigade-api"
	testSubject  = "01938a10-0000-7000-8000-000000001001"
)

// fakeKeycloak serves the public half of its keys, as Keycloak's JWKS endpoint does, and counts the fetches.
type fakeKeycloak struct {
	url     string
	keys    []jose.JSONWebKey
	fetches int
}

func newFakeKeycloak(t *testing.T, keys ...jose.JSONWebKey) *fakeKeycloak {
	t.Helper()
	f := &fakeKeycloak{keys: keys}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.fetches++
		var set jose.JSONWebKeySet
		for _, k := range f.keys {
			set.Keys = append(set.Keys, k.Public())
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(set); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func newKey(t *testing.T, kid string) jose.JSONWebKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return jose.JSONWebKey{Key: k, KeyID: kid, Algorithm: "RS256", Use: "sig"}
}

// claims returns a valid token's claims, with changes on top.
func claims(changes map[string]any) map[string]any {
	c := map[string]any{
		"iss": testIssuer, "aud": testAudience, "sub": testSubject,
		"exp": time.Now().Add(time.Minute).Unix(), "roles": []string{"customer", "courier"},
	}
	for k, v := range changes {
		c[k] = v
	}
	return c
}

func sign(t *testing.T, alg jose.SignatureAlgorithm, key any, claims map[string]any) string {
	t.Helper()
	s, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jwt.Signed(s).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestVerifyReturnsCaller(t *testing.T) {
	key := newKey(t, "a")
	kc := newFakeKeycloak(t, key)
	v := NewVerifier(t.Context(), testIssuer, testAudience, kc.url)

	for range 2 {
		c, err := v.Verify(t.Context(), sign(t, jose.RS256, key, claims(nil)))
		if err != nil {
			t.Fatal(err)
		}
		if c.ID.String() != testSubject || !slices.Equal(c.Roles, []Role{RoleCustomer, RoleCourier}) {
			t.Errorf("caller = %+v", c)
		}
		if !c.HasRole(RoleCourier) || c.HasRole(RoleRestaurant) {
			t.Errorf("HasRole doesn't match the roles %v", c.Roles)
		}
	}
	if kc.fetches != 1 {
		t.Errorf("fetched the keys %d times for 2 tokens, want 1", kc.fetches)
	}
}

func TestVerifyRejects(t *testing.T) {
	key := newKey(t, "a")
	kc := newFakeKeycloak(t, key)
	v := NewVerifier(t.Context(), testIssuer, testAudience, kc.url)

	valid := sign(t, jose.RS256, key, claims(nil))
	// Another token's claims under the valid token's signature.
	parts := strings.Split(valid, ".")
	parts[1] = strings.Split(sign(t, jose.RS256, key, claims(map[string]any{"roles": []string{"restaurant"}})), ".")[1]

	tests := []struct {
		name, token, want string
	}{
		{"expired", sign(t, jose.RS256, key, claims(map[string]any{"exp": time.Now().Add(-time.Second).Unix()})), "expired"},
		{"wrong issuer", sign(t, jose.RS256, key, claims(map[string]any{"iss": "http://evil.test"})), "different provider"},
		{"wrong audience", sign(t, jose.RS256, key, claims(map[string]any{"aud": "brigade-web"})), "audience"},
		{"tampered claims", strings.Join(parts, "."), "signature"},
		{"another key with the same ID", sign(t, jose.RS256, newKey(t, "a"), claims(nil)), "signature"},
		{"HMAC algorithm", sign(t, jose.HS256, []byte("0123456789abcdef0123456789abcdef"), claims(nil)), "algorithm"},
		{"subject not a UUID", sign(t, jose.RS256, key, claims(map[string]any{"sub": "jake"})), "not a UUID"},
		{"not a token", "nonsense", "malformed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.Verify(t.Context(), tt.token)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

// TestVerifyFetchesRotatedKey checks that a token signed with a new key works without a restart.
func TestVerifyFetchesRotatedKey(t *testing.T) {
	old, next := newKey(t, "old"), newKey(t, "next")
	kc := newFakeKeycloak(t, old)
	v := NewVerifier(t.Context(), testIssuer, testAudience, kc.url)
	if _, err := v.Verify(t.Context(), sign(t, jose.RS256, old, claims(nil))); err != nil {
		t.Fatal(err)
	}

	kc.keys = []jose.JSONWebKey{next, old}
	for _, k := range []jose.JSONWebKey{next, old} {
		if _, err := v.Verify(t.Context(), sign(t, jose.RS256, k, claims(nil))); err != nil {
			t.Errorf("key %s: %v", k.KeyID, err)
		}
	}
}
