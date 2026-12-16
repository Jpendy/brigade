package badimportshttp

import (
	"net/http"

	"github.com/jackc/pgx/v5"

	"github.com/Jpendy/brigade/pkg/dbx"

	. "github.com/Jpendy/brigade/internal/badimports"
	"github.com/Jpendy/brigade/internal/badimports/internal/badimportsdb"
	"github.com/Jpendy/brigade/internal/layered/internal/layereddb"
	"github.com/Jpendy/brigade/internal/testdb"
)

func Register(mux *http.ServeMux, s *Service) {}
