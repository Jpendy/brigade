// Package leaky is a shared package that imports pgx, a domain's db package, testdb and a module package outside
// internal/: all flagged.
package leaky

import (
	"github.com/jackc/pgx/v5"

	"github.com/Jpendy/brigade/internal/orders/internal/ordersdb"
	"github.com/Jpendy/brigade/internal/testdb"
	"github.com/Jpendy/brigade/pkg/dbx"
)

var _, _, _, _ = pgx.ErrNoRows, ordersdb.New, testdb.Start, dbx.Pool
