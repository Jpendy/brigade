package lintbans

import (
	"context"

	. "github.com/jackc/pgx/v5/pgxpool"
)

func OpenDot(ctx context.Context, url string) (*Pool, error) {
	return New(ctx, url)
}
