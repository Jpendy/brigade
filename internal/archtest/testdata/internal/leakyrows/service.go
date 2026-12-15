package leakyrows

import (
	"context"

	rows "github.com/Jpendy/brigade/internal/leakyrows/leakyrowsdb"
)

// Allowed: the Queries handle as a named struct field.
type Service struct{ q *rows.Queries }

// Flagged: a row wrapped in a struct the service could return.
type menu struct{ Items []rows.Item }

// Flagged: an embedded Queries, which would promote the repository's methods to the handler.
type store struct{ *rows.Queries }

// Flagged: an alias of Queries, which a field or signature could then use unseen.
type repo = rows.Queries

// Flagged: a row in the signature. The body's use is allowed.
func (s *Service) get(ctx context.Context) (rows.Item, error) {
	return s.q.Get(ctx)
}
