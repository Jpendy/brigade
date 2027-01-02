package main

import (
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Jpendy/brigade/internal/auth"
	"github.com/Jpendy/brigade/internal/auth/authtest"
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
	testdb.Seed(t, pool)
	keycloak := authtest.Start(t)
	handler, err := newHandler(slog.New(slog.DiscardHandler), pool, auth.NewVerifier(t.Context(), authtest.Issuer, authtest.Audience, keycloak.URL))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.Config.Protocols = serverProtocols()
	srv.Config.ErrorLog = log.New(failOnWrite{t}, "", 0)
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

	h2c := new(http.Protocols)
	h2c.SetUnencryptedHTTP2(true)
	client := &http.Client{Transport: &http.Transport{Protocols: h2c}}

	t.Run("gRPC over h2c reaches both domains through the middleware", func(t *testing.T) {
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
			GetOrder(t.Context(), withToken(keycloak.Token(t, nil), &ordersv1.GetOrderRequest{OrderId: "not-a-uuid"}))
		wantCode(t, err, connect.CodeInvalidArgument)
	})

	// Who may call what (ADR-0011), over both protocols callers use.
	for name, opt := range map[string]connect.ClientOption{"json": connect.WithProtoJSON(), "grpc": connect.WithGRPC()} {
		t.Run("auth over "+name, func(t *testing.T) {
			catalog := catalogv1connect.NewCatalogServiceClient(client, srv.URL, opt)
			orders := ordersv1connect.NewOrderServiceClient(client, srv.URL, opt)
			order := &ordersv1.PlaceOrderRequest{
				RestaurantId: "01938a10-0000-7000-8000-000000000001", // from seed/dev.sql
				Items:        []*ordersv1.PlaceOrderItem{{MenuItemId: "01938a10-0000-7000-8000-000000000102", Quantity: 1}},
			}

			if _, err := catalog.ListRestaurants(t.Context(), connect.NewRequest(&catalogv1.ListRestaurantsRequest{})); err != nil {
				t.Errorf("the catalog without a token: %v", err)
			}

			valid := keycloak.Token(t, nil)
			// A courier's claims under the customer token's signature.
			tampered := strings.Split(valid, ".")
			tampered[1] = strings.Split(keycloak.Token(t, map[string]any{"roles": []string{"customer", "courier"}}), ".")[1]
			for _, testCase := range []struct {
				name, token string
				want        connect.Code
			}{
				{"no token", "", connect.CodeUnauthenticated},
				{"expired", keycloak.Token(t, map[string]any{"exp": time.Now().Add(-time.Second).Unix()}), connect.CodeUnauthenticated},
				{"tampered", strings.Join(tampered, "."), connect.CodeUnauthenticated},
				{"wrong role", keycloak.Token(t, map[string]any{"roles": []string{"courier"}}), connect.CodePermissionDenied},
			} {
				t.Run(testCase.name, func(t *testing.T) {
					_, err := orders.PlaceOrder(t.Context(), withToken(testCase.token, order))
					wantCode(t, err, testCase.want)
					_, err = orders.ListOrders(t.Context(), withToken(testCase.token, &ordersv1.ListOrdersRequest{}))
					wantCode(t, err, testCase.want)
				})
			}

			placed, err := orders.PlaceOrder(t.Context(), withToken(valid, order))
			if err != nil {
				t.Fatal(err)
			}
			if got := placed.Msg.GetOrder().GetCustomerId(); got != authtest.Subject {
				t.Errorf("the order's customer = %s, want the token's, %s", got, authtest.Subject)
			}
			get := &ordersv1.GetOrderRequest{OrderId: placed.Msg.GetOrder().GetId()}
			if _, err := orders.GetOrder(t.Context(), withToken(valid, get)); err != nil {
				t.Errorf("the customer's own order: %v", err)
			}
			other := keycloak.Token(t, map[string]any{"sub": "01938a10-0000-7000-8000-000000001009"})
			_, err = orders.GetOrder(t.Context(), withToken(other, get))
			wantCode(t, err, connect.CodeNotFound)

			if _, err := orders.ListOrders(t.Context(), withToken(valid, &ordersv1.ListOrdersRequest{})); err != nil {
				t.Errorf("the customer's own list: %v", err)
			}
		})
	}
}

// failOnWrite is the server's error log. Nothing these tests do is a server error, a refused caller included, so a line
// here fails the test: main logs each one at ERROR.
type failOnWrite struct{ t *testing.T }

func (f failOnWrite) Write(data []byte) (int, error) {
	f.t.Errorf("the server logged an error: %s", data)
	return len(data), nil
}

// withToken is a request that carries token, if there is one.
func withToken[T any](token string, msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	if token != "" {
		req.Header().Set("Authorization", "Bearer "+token)
	}
	return req
}

func wantCode(t *testing.T, err error, want connect.Code) {
	t.Helper()
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) || connectErr.Code() != want {
		t.Errorf("err = %v, want code %v", err, want)
	}
}
