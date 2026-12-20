package badimports

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"net/http"
	"net/http/httptest"

	"github.com/Jpendy/brigade/internal/httpjson"
	"github.com/Jpendy/brigade/internal/testdb"
	badimportsv1 "github.com/Jpendy/brigade/internal/gen/brigade/badimports/v1"
	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"
	"github.com/Jpendy/brigade/internal/connecterr"
	"github.com/Jpendy/brigade/internal/auth"
)

type Service struct{}

var _, _, _, _, _, _, _, _, _, _, _ = json.Marshal, jsonv2.Marshal, http.StatusOK, httptest.NewRecorder, httpjson.Write, testdb.Start, badimportsv1.File, connect.NewError, timestamppb.Now, connecterr.Internal, auth.CallerFrom
