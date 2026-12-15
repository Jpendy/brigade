package handlerreach

import "github.com/Jpendy/brigade/internal/handlerreach/handlerreachdb"

// Imported without an alias, the form real domains use.
type Service struct{ q *handlerreachdb.Queries }
