package main

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"

	catalogv1 "github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1/catalogv1connect"
	ordersv1 "github.com/Jpendy/brigade/internal/gen/brigade/orders/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/orders/v1/ordersv1connect"
	"github.com/Jpendy/brigade/internal/httpmw"
	"github.com/Jpendy/brigade/internal/testdb"
)

// TestServiceAgainstPostgres runs the wired handler against a real, migrated Postgres, served with main's protocols:
// readiness passes over HTTP/1.1, each domain's service is registered, gRPC works over h2c, and every response,
// gRPC's included, goes through the middleware (ADR-0007, ADR-0008).
func TestServiceAgainstPostgres(t *testing.T) {
	pool := testdb.Start(t)
	srv := httptest.NewUnstartedServer(newHandler(slog.New(slog.DiscardHandler), pool))
	srv.Config.Protocols = serverProtocols()
	srv.Start()
	t.Cleanup(srv.Close)

	t.Run("readiness over HTTP/1.1", func(t *testing.T) {
		res, err := srv.Client().Get(srv.URL + "/readyz")
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK || res.Header.Get(httpmw.HeaderRequestID) == "" {
			t.Errorf("status %d, request ID %q; want 200 and an ID", res.StatusCode, res.Header.Get(httpmw.HeaderRequestID))
		}
	})

	t.Run("JSON over HTTP/1.1, as curl sends it", func(t *testing.T) {
		// 400 comes from the catalog's handler; an unregistered route would be 404.
		res, err := srv.Client().Post(srv.URL+catalogv1connect.CatalogServiceGetMenuProcedure, "application/json",
			strings.NewReader(`{"restaurant_id":"not-a-uuid"}`))
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusBadRequest || res.Header.Get(httpmw.HeaderRequestID) == "" {
			t.Errorf("status %d, request ID %q; want 400 and an ID", res.StatusCode, res.Header.Get(httpmw.HeaderRequestID))
		}
	})

	t.Run("gRPC over h2c reaches both domains through the middleware", func(t *testing.T) {
		h2c := new(http.Protocols)
		h2c.SetUnencryptedHTTP2(true)
		client := &http.Client{Transport: &http.Transport{Protocols: h2c}}

		res, err := catalogv1connect.NewCatalogServiceClient(client, srv.URL, connect.WithGRPC()).
			ListRestaurants(t.Context(), connect.NewRequest(&catalogv1.ListRestaurantsRequest{}))
		if err != nil {
			t.Fatal(err)
		}
		if res.Header().Get(httpmw.HeaderRequestID) == "" {
			t.Error("gRPC response has no request ID: the middleware chain isn't applied")
		}

		// InvalidArgument comes from the orders handler; an unregistered service would be Unimplemented.
		_, err = ordersv1connect.NewOrderServiceClient(client, srv.URL, connect.WithGRPC()).
			GetOrder(t.Context(), connect.NewRequest(&ordersv1.GetOrderRequest{OrderId: "not-a-uuid"}))
		var ce *connect.Error
		if !errors.As(err, &ce) || ce.Code() != connect.CodeInvalidArgument {
			t.Errorf("err = %v, want InvalidArgument", err)
		}
	})
}
