package lintbans

import (
	"context"
	"testing"

	"github.com/Jpendy/brigade/internal/auth"
	"github.com/Jpendy/brigade/internal/auth/authtest"
)

// forge signs its own token and puts a caller on the context that no one verified (ADR-0011).
func forge(ctx context.Context, t *testing.T) context.Context {
	_ = authtest.NewKey(t, "forged")
	return auth.WithCaller(ctx, auth.Caller{})
}
