package layeredhttp

import (
	"net/http"

	"github.com/Jpendy/brigade/internal/httpjson"
	"github.com/Jpendy/brigade/internal/layered"
)

func Register(mux *http.ServeMux, s *layered.Service) { _ = httpjson.Write }
