package lintbans

import (
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4/jwt"
)

// tokens reads a token outside internal/auth, where nothing makes sure it is checked first (ADR-0010 §2).
func tokens(t *jwt.JSONWebToken, _ *oidc.IDToken) error {
	return t.UnsafeClaimsWithoutVerification(new(struct{}))
}
