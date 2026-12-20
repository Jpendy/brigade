package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/Jpendy/brigade/internal/auth/authtest"
)

func TestVerifyReturnsCaller(t *testing.T) {
	key := authtest.NewKey(t, "a")
	kc := authtest.Start(t, key)
	v := NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, kc.URL)

	roles := map[string]any{"roles": []string{"customer", "courier"}}
	for range 2 {
		c, err := v.Verify(t.Context(), kc.Token(t, roles))
		if err != nil {
			t.Fatal(err)
		}
		if c.ID.String() != authtest.Subject || !slices.Equal(c.Roles, []Role{RoleCustomer, RoleCourier}) {
			t.Errorf("caller = %+v", c)
		}
		if !c.HasRole(RoleCourier) || c.HasRole(RoleRestaurant) {
			t.Errorf("HasRole doesn't match the roles %v", c.Roles)
		}
	}
	if kc.Fetches.Load() != 1 {
		t.Errorf("fetched the keys %d times for 2 tokens, want 1: a cached key must work without Keycloak (ADR-0011 §2)", kc.Fetches.Load())
	}
}

func TestVerifyRejects(t *testing.T) {
	key := authtest.NewKey(t, "a")
	kc := authtest.Start(t, key)
	v := NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, kc.URL)

	valid := authtest.Sign(t, jose.RS256, key, authtest.Claims(nil))
	// Another token's claims under the valid token's signature.
	parts := strings.Split(valid, ".")
	parts[1] = strings.Split(authtest.Sign(t, jose.RS256, key, authtest.Claims(map[string]any{"roles": []string{"restaurant"}})), ".")[1]

	tests := []struct {
		name, token, want string
	}{
		{"expired", authtest.Sign(t, jose.RS256, key, authtest.Claims(map[string]any{"exp": time.Now().Add(-time.Second).Unix()})), "expired"},
		{"wrong issuer", authtest.Sign(t, jose.RS256, key, authtest.Claims(map[string]any{"iss": "http://evil.test"})), "different provider"},
		{"wrong audience", authtest.Sign(t, jose.RS256, key, authtest.Claims(map[string]any{"aud": "brigade-web"})), "audience"},
		{"tampered claims", strings.Join(parts, "."), "signature"},
		{"another key with the same ID", authtest.Sign(t, jose.RS256, authtest.NewKey(t, "a"), authtest.Claims(nil)), "signature"},
		{"HMAC algorithm", authtest.Sign(t, jose.HS256, []byte("0123456789abcdef0123456789abcdef"), authtest.Claims(nil)), "algorithm"},
		{"subject not a UUID", authtest.Sign(t, jose.RS256, key, authtest.Claims(map[string]any{"sub": "jake"})), "not a UUID"},
		{"not a token", "nonsense", "malformed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.Verify(t.Context(), tt.token)
			if err == nil {
				t.Fatal("want an error, got nil")
			}
			if errors.Is(err, ErrKeysUnavailable) {
				t.Errorf("error %q is ErrKeysUnavailable, but the keys were fetched", err)
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

// TestVerifyFetchesRotatedKey checks that a token signed with a new key works without a restart.
func TestVerifyFetchesRotatedKey(t *testing.T) {
	old, next := authtest.NewKey(t, "old"), authtest.NewKey(t, "next")
	kc := authtest.Start(t, old)
	v := NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, kc.URL)
	if _, err := v.Verify(t.Context(), authtest.Sign(t, jose.RS256, old, authtest.Claims(nil))); err != nil {
		t.Fatal(err)
	}

	kc.Keys = []jose.JSONWebKey{next, old}
	for _, k := range []jose.JSONWebKey{next, old} {
		if _, err := v.Verify(t.Context(), authtest.Sign(t, jose.RS256, k, authtest.Claims(nil))); err != nil {
			t.Errorf("key %s: %v", k.KeyID, err)
		}
	}
}

// TestVerifyTellsAnOutageFromABadToken checks every way the key fetch can fail. It also pins how go-oidc wraps a failed
// fetch, which fetchErrSaver relies on.
func TestVerifyTellsAnOutageFromABadToken(t *testing.T) {
	key := authtest.NewKey(t, "a")
	token := authtest.Sign(t, jose.RS256, key, authtest.Claims(nil))
	down := httptest.NewServer(nil)
	down.Close()
	answers := func(code int, body string) string {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			_, _ = w.Write([]byte(body))
		}))
		t.Cleanup(srv.Close)
		return srv.URL
	}
	for name, url := range map[string]string{
		"unreachable": down.URL,
		"error page":  answers(http.StatusBadGateway, "bad gateway"),
		"not JSON":    answers(http.StatusOK, "<html>"),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, url).Verify(t.Context(), token)
			if !errors.Is(err, ErrKeysUnavailable) {
				t.Errorf("err = %v, want ErrKeysUnavailable", err)
			}
		})
	}

	t.Run("a client that left is not an outage", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, down.URL).Verify(ctx, token)
		if !errors.Is(err, context.Canceled) || errors.Is(err, ErrKeysUnavailable) {
			t.Errorf("err = %v, want context.Canceled only", err)
		}
	})
}
