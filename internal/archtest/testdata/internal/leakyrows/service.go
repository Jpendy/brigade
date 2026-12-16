package leakyrows

import (
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	rows "github.com/Jpendy/brigade/internal/leakyrows/internal/leakyrowsdb"
)

type Service struct {
	q             *rows.Queries // allowed: unexported
	Rows          []rows.Row    // flagged: an exported field
	*rows.Queries               // flagged: embedding promotes the repository's methods
	pool          *pgxpool.Pool // allowed: unexported
}

type alias = rows.Row // flagged: a type declaration

func (s *Service) Pool() *pgxpool.Pool { return s.pool } // flagged: an exported signature

func Find() rows.Row { return rows.Row{} } // flagged: an exported signature

func Visit(fn func(*rows.Queries)) {} // flagged: a callback hands the repository out

func New(pool *pgxpool.Pool) *Service { return nil } // allowed: a parameter flows in

func find() rows.Row { return rows.Row{} } // allowed: unexported

func Tx() pgx.Tx { return nil } // flagged: pgx's root package, named pgx though its path ends in v5

// raw is unexported, but embedded in an exported type its exported field Insert would be promoted: the API pin lists it.
type raw struct {
	Insert func()
}

var shared *rows.Queries // flagged: a package-level var
