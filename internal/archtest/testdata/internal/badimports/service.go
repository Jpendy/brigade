package badimports

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"net/http"
	"net/http/httptest"

	"github.com/Jpendy/brigade/internal/httpjson"
	"github.com/Jpendy/brigade/internal/testdb"
)

type Service struct{}

var _, _, _, _, _, _ = json.Marshal, jsonv2.Marshal, http.StatusOK, httptest.NewRecorder, httpjson.Write, testdb.Start
