// Package layered follows every rule; nothing in it is flagged.
package layered

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/layered/internal/layereddb"
)

// ErrMissing is a domain error.
var ErrMissing = error(nil)

// Thing is a domain type.
type Thing struct {
	ID   int64
	Name string
	note string
}

// Service holds the repository and pool in unexported fields, which other packages can't reach.
type Service struct {
	q    *layereddb.Queries
	pool *pgxpool.Pool
}

// New takes a pool: a parameter flows in, so it is allowed.
func New(pool *pgxpool.Pool) *Service { return &Service{q: &layereddb.Queries{}, pool: pool} }

// Get is exported and names no db type.
func (s *Service) Get(ctx context.Context, id int64) (Thing, error) {
	row := layereddb.Thing{ID: id}
	return Thing{ID: row.ID}, nil
}

// row's signature names a db type, which is fine: it is unexported.
func (s *Service) row(id int64) layereddb.Thing { return layereddb.Thing{ID: id} }

// ID is an alias, Max a constant, Reader an interface that embeds another, and Page a generic type: each has its
// own line in the API listing.
type ID = int64

const Max = 5

type Reader interface {
	Read() error
	io.Closer
}

type Page[T any] struct {
	Items []T
}
