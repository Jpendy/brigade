// Opens its own pool through the plain import: flagged. aliased.go and dot.go do the same through an alias and a dot import.
package lintbans

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	return pgxpool.New(ctx, url)
}
