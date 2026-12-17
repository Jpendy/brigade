package lintbans

import (
	"context"

	pp "github.com/jackc/pgx/v5/pgxpool"
)

func OpenWithConfig(ctx context.Context, cfg *pp.Config) (*pp.Pool, error) {
	return pp.NewWithConfig(ctx, cfg)
}
