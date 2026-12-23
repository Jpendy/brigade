package ordershttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/Jpendy/brigade/internal/auth"
	"github.com/Jpendy/brigade/internal/catalog"
	ordersv1 "github.com/Jpendy/brigade/internal/gen/brigade/orders/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/orders/v1/ordersv1connect"
	"github.com/Jpendy/brigade/internal/orders"
	"github.com/Jpendy/brigade/internal/orders/ordershttp"
	"github.com/Jpendy/brigade/internal/testdb"
)

// Fixed IDs from seed/dev.sql.
const (
	burgerID      = "01938a10-0000-7000-8000-000000000001"
	classicBurger = "01938a10-0000-7000-8000-000000000101" // 1150 cents
	fries         = "01938a10-0000-7000-8000-000000000102" // 450 cents
	truffleBurger = "01938a10-0000-7000-8000-000000000103" // unavailable
	tonkotsuRamen = "01938a10-0000-7000-8000-000000000201" // Mise Noodle Bar's
	customerID    = "0193f000-0000-7000-8000-000000000001"
	otherCustomer = "0193f000-0000-7000-8000-000000000002"
	unknownID     = "0193f000-0000-7000-8000-00000000dead"
)

// startServer serves handler over HTTP/2 with TLS, which gRPC needs; srv.Client() trusts the test certificate.
func startServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	srv := httptest.NewUnstartedServer(handler)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

// as serves the orders API to the customer with the given ID, as if the auth middleware had verified their token.
func as(customer string, service *orders.Service) http.Handler {
	mux := http.NewServeMux()
	ordershttp.Register(mux, service)
	caller := auth.Caller{ID: uuid.MustParse(customer), Roles: []auth.Role{auth.RoleCustomer}}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(auth.WithCaller(r.Context(), caller)))
	})
}

// protocols are the two ways callers reach the API (ADR-0008): JSON over HTTP, as curl uses it, and gRPC, as the BFF
// and the outposts will. Every case runs over both.
func protocols() map[string]connect.ClientOption {
	return map[string]connect.ClientOption{"json": connect.WithProtoJSON(), "grpc": connect.WithGRPC()}
}

// order is a PlaceOrderRequest to restaurant.
func order(restaurant string, lines ...*ordersv1.PlaceOrderItem) *ordersv1.PlaceOrderRequest {
	return &ordersv1.PlaceOrderRequest{RestaurantId: restaurant, Items: lines}
}

// line is one order line: a menu item and how many.
func line(menuItemID string, qty int64) *ordersv1.PlaceOrderItem {
	return &ordersv1.PlaceOrderItem{MenuItemId: menuItemID, Quantity: qty}
}

func TestOrdersAPI(t *testing.T) {
	pool := testdb.Start(t)
	testdb.Seed(t, pool)

	svc := orders.New(pool, catalog.New(pool))
	srv := startServer(t, as(customerID, svc))
	otherSrv := startServer(t, as(otherCustomer, svc))

	for name, opt := range protocols() {
		client := ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL, opt)
		place := func(t *testing.T, req *ordersv1.PlaceOrderRequest) (*ordersv1.Order, error) {
			t.Helper()
			res, err := client.PlaceOrder(t.Context(), connect.NewRequest(req))
			if err != nil {
				return nil, err
			}
			return res.Msg.GetOrder(), nil
		}
		get := func(t *testing.T, id string) (*ordersv1.Order, error) {
			t.Helper()
			res, err := client.GetOrder(t.Context(), connect.NewRequest(&ordersv1.GetOrderRequest{OrderId: id}))
			if err != nil {
				return nil, err
			}
			return res.Msg.GetOrder(), nil
		}

		t.Run(name, func(t *testing.T) {
			t.Run("places an order priced from the menu and reads it back", func(t *testing.T) {
				placed, err := place(t, order(burgerID, line(classicBurger, 2), line(fries, 1)))
				if err != nil {
					t.Fatal(err)
				}
				if placed.GetCustomerId() != customerID || placed.GetRestaurantId() != burgerID {
					t.Errorf("customer %s, restaurant %s; want %s, %s", placed.GetCustomerId(), placed.GetRestaurantId(), customerID, burgerID)
				}
				if want := int64(2*1150 + 450); placed.GetSubtotalCents() != want {
					t.Errorf("subtotal = %d, want %d", placed.GetSubtotalCents(), want)
				}
				// Every field is compared: the handler copies them by hand. GetOrder goes through the same conversion, so
				// comparing the two below can't catch a dropped field.
				wantLines := []*ordersv1.OrderLine{
					{MenuItemId: classicBurger, Name: "Classic Burger", UnitPriceCents: 1150, Quantity: 2},
					{MenuItemId: fries, Name: "Fries", UnitPriceCents: 450, Quantity: 1},
				}
				lines := placed.GetItems()
				if len(lines) != len(wantLines) {
					t.Fatalf("items = %v, want %v", lines, wantLines)
				}
				for i := range wantLines {
					if !proto.Equal(lines[i], wantLines[i]) {
						t.Errorf("line %d = %v, want %v", i, lines[i], wantLines[i])
					}
				}
				if createdAt := placed.GetCreatedAt(); createdAt == nil || time.Since(createdAt.AsTime()) > time.Minute {
					t.Errorf("created_at = %v, want about now", createdAt)
				}
				if placed.GetId() == "" {
					t.Error("id is not set")
				}

				got, err := get(t, placed.GetId())
				if err != nil {
					t.Fatal(err)
				}
				if !proto.Equal(got, placed) {
					t.Errorf("read back %v, want the placed order %v", got, placed)
				}

				other := ordersv1connect.NewOrderServiceClient(otherSrv.Client(), otherSrv.URL, opt)
				_, err = other.GetOrder(t.Context(), connect.NewRequest(&ordersv1.GetOrderRequest{OrderId: placed.GetId()}))
				wantCode(t, err, connect.CodeNotFound) // another customer can't tell that the order exists
			})

			t.Run("keeps the price paid after the menu price changes", func(t *testing.T) {
				placed, err := place(t, order(burgerID, line(fries, 1)))
				if err != nil {
					t.Fatal(err)
				}
				// Restore the seed price afterwards so other subtests see the menu as seeded.
				if _, err := pool.Exec(context.Background(), `UPDATE catalog.menu_items SET price_cents = 999 WHERE id = $1`, fries); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					_, _ = pool.Exec(context.Background(), `UPDATE catalog.menu_items SET price_cents = 450 WHERE id = $1`, fries)
				})

				got, err := get(t, placed.GetId())
				if err != nil {
					t.Fatal(err)
				}
				if got.GetSubtotalCents() != 450 || got.GetItems()[0].GetUnitPriceCents() != 450 {
					t.Errorf("subtotal %d, unit price %d; want 450 for both", got.GetSubtotalCents(), got.GetItems()[0].GetUnitPriceCents())
				}
			})

			t.Run("rejects what the menu can't sell", func(t *testing.T) {
				tests := []struct {
					name string
					req  *ordersv1.PlaceOrderRequest
					want connect.Code
				}{
					{"unknown restaurant", order(unknownID, line(fries, 1)), connect.CodeNotFound},
					{"unknown item", order(burgerID, line(unknownID, 1)), connect.CodeFailedPrecondition},
					{"unavailable item", order(burgerID, line(truffleBurger, 1)), connect.CodeFailedPrecondition},
					{"another restaurant's item", order(burgerID, line(tonkotsuRamen, 1)), connect.CodeFailedPrecondition},
				}
				for _, testCase := range tests {
					t.Run(testCase.name, func(t *testing.T) {
						_, err := place(t, testCase.req)
						wantCode(t, err, testCase.want)
					})
				}
			})

			t.Run("FailedPrecondition names the items that can't be ordered", func(t *testing.T) {
				_, err := place(t, order(burgerID, line(fries, 1), line(truffleBurger, 1)))
				var connectErr *connect.Error
				if !errors.As(err, &connectErr) {
					t.Fatalf("err = %v, want a Connect error", err)
				}
				var ids []string
				for _, detail := range connectErr.Details() {
					value, derr := detail.Value()
					if unavailable, ok := value.(*ordersv1.UnavailableItems); derr == nil && ok {
						ids = unavailable.GetMenuItemIds()
					}
				}
				if len(ids) != 1 || ids[0] != truffleBurger {
					t.Errorf("menu_item_ids = %v, want [%s]", ids, truffleBurger)
				}
			})

			t.Run("GetOrder errors", func(t *testing.T) {
				_, err := get(t, "not-a-uuid")
				wantCode(t, err, connect.CodeInvalidArgument)
				_, err = get(t, unknownID)
				wantCode(t, err, connect.CodeNotFound)
			})
		})
	}

	t.Run("a database failure is Internal and hides the cause", func(t *testing.T) {
		// A missing table makes the queries fail inside Postgres, as a broken database would. The error's text names
		// the table, so it must not reach the client. This runs last: no other subtest is using the table.
		if _, err := pool.Exec(context.Background(), `ALTER TABLE orders.orders RENAME TO orders_gone`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `ALTER TABLE orders.orders_gone RENAME TO orders`)
		})
		client := ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL)
		_, placeErr := client.PlaceOrder(t.Context(), connect.NewRequest(order(burgerID, line(fries, 1))))
		_, getErr := client.GetOrder(t.Context(), connect.NewRequest(&ordersv1.GetOrderRequest{OrderId: unknownID}))
		for _, err := range []error{placeErr, getErr} {
			var connectErr *connect.Error
			if !errors.As(err, &connectErr) || connectErr.Code() != connect.CodeInternal || connectErr.Message() != "internal error" {
				t.Errorf("err = %v, want Internal with the bare message", err)
			}
		}
	})
}

// TestNoCallerIsRefused checks that a method reached without the auth middleware fails, rather than acting for an
// all-zero customer. No database is needed: it fails before the service runs.
func TestNoCallerIsRefused(t *testing.T) {
	mux := http.NewServeMux()
	ordershttp.Register(mux, nil)
	srv := startServer(t, mux)
	client := ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL)
	_, placeErr := client.PlaceOrder(t.Context(), connect.NewRequest(order(burgerID, line(fries, 1))))
	_, getErr := client.GetOrder(t.Context(), connect.NewRequest(&ordersv1.GetOrderRequest{OrderId: unknownID}))
	for _, err := range []error{placeErr, getErr} {
		// The message tells a refusal from a crash on the nil service, which the client also sees as Internal.
		var connectErr *connect.Error
		if !errors.As(err, &connectErr) || connectErr.Code() != connect.CodeInternal || connectErr.Message() != "internal error" {
			t.Errorf("err = %v, want Internal with the bare message", err)
		}
	}
}

func wantCode(t *testing.T, err error, want connect.Code) {
	t.Helper()
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) || connectErr.Code() != want {
		t.Errorf("err = %v, want code %v", err, want)
	}
}
