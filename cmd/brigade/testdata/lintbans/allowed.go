// Sits under cmd/, where some bans are lifted (ADR-0007 §4). Starting a context and printing are allowed here, so
// golangci-lint must not flag them; reading the environment is still banned, so it must flag os.Getenv. Each exclusion
// is scoped to its own ban, and this fails if one is widened to all of forbidigo. One call per line: golangci-lint
// reports one issue per line.
package lintbans

import (
	"context"
	"fmt"
	"os"
)

func Allowed() context.Context {
	v := os.Getenv("A")
	fmt.Println(v)
	return context.Background()
}
