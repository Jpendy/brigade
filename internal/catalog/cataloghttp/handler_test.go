package cataloghttp_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/proto"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/catalog/cataloghttp"
	catalogv1 "github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1/catalogv1connect"
	"github.com/Jpendy/brigade/internal/testdb"
)

// Fixed IDs from seed/dev.sql.
const (
	burgerID = "01938a10-0000-7000-8000-000000000001"
	noodleID = "01938a10-0000-7000-8000-000000000002"
)

func TestCatalogAPI(t *testing.T) {
	pool := testdb.Start(t)
	testdb.Seed(t, pool)

	// A restaurant with no menu items, for the empty-menu case.
	const emptyID = "01938a10-0000-7000-8000-0000000000ff"
	if _, err := pool.Exec(context.Background(), `INSERT INTO catalog.restaurants (id, name) VALUES ($1, 'Empty Kitchen')`, emptyID); err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	cataloghttp.Register(mux, catalog.New(pool))
	// gRPC needs HTTP/2; the test server offers it over TLS, and srv.Client() trusts the test certificate.
	srv := httptest.NewUnstartedServer(mux)
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)

	// The two ways callers reach the API (ADR-0008): JSON over HTTP, as curl uses it, and gRPC, as the BFF and the
	// outposts will. Every case runs over both.
	protocols := map[string]connect.ClientOption{
		"json": connect.WithProtoJSON(),
		"grpc": connect.WithGRPC(),
	}
	for name, opt := range protocols {
		client := catalogv1connect.NewCatalogServiceClient(srv.Client(), srv.URL, opt)
		menu := func(t *testing.T, id string) (*catalogv1.GetMenuResponse, error) {
			t.Helper()
			res, err := client.GetMenu(t.Context(), connect.NewRequest(&catalogv1.GetMenuRequest{RestaurantId: id}))
			if err != nil {
				return nil, err
			}
			return res.Msg, nil
		}

		t.Run(name, func(t *testing.T) {
			t.Run("lists restaurants sorted by name", func(t *testing.T) {
				res, err := client.ListRestaurants(t.Context(), connect.NewRequest(&catalogv1.ListRestaurantsRequest{}))
				if err != nil {
					t.Fatal(err)
				}
				want := []string{"Brigade Burger", "Empty Kitchen", "Expo Tacos", "Mise Noodle Bar"}
				got := res.Msg.GetRestaurants()
				if len(got) != len(want) {
					t.Fatalf("got %d restaurants, want %d", len(got), len(want))
				}
				for i := range want {
					if got[i].GetName() != want[i] {
						t.Errorf("restaurant %d = %q, want %q", i, got[i].GetName(), want[i])
					}
				}
			})

			t.Run("menu shows available items only, sorted, with prices in cents", func(t *testing.T) {
				burgerMenu, err := menu(t, burgerID)
				if err != nil {
					t.Fatal(err)
				}
				if restaurant := burgerMenu.GetRestaurant(); restaurant.GetId() != burgerID || restaurant.GetName() != "Brigade Burger" {
					t.Errorf("restaurant = %v", restaurant)
				}
				// Truffle Burger is unavailable, so it's hidden. Every field is compared: the handler copies them by hand.
				want := []*catalogv1.MenuItem{
					{Id: "01938a10-0000-7000-8000-000000000101", Name: "Classic Burger", Description: "Beef patty, cheddar, pickles", PriceCents: 1150},
					{Id: "01938a10-0000-7000-8000-000000000102", Name: "Fries", Description: "Hand-cut, sea salt", PriceCents: 450},
				}
				items := burgerMenu.GetItems()
				if len(items) != len(want) {
					t.Fatalf("items = %v, want %v", items, want)
				}
				for i := range want {
					if !proto.Equal(items[i], want[i]) {
						t.Errorf("item %d = %v, want %v", i, items[i], want[i])
					}
				}
			})

			t.Run("menu of another restaurant doesn't leak items", func(t *testing.T) {
				noodleMenu, err := menu(t, noodleID)
				if err != nil {
					t.Fatal(err)
				}
				if items := noodleMenu.GetItems(); len(items) != 2 || items[0].GetName() != "Gyoza" {
					t.Errorf("items = %v", items)
				}
			})

			t.Run("empty menu has the restaurant and no items", func(t *testing.T) {
				emptyMenu, err := menu(t, emptyID)
				if err != nil {
					t.Fatal(err)
				}
				if emptyMenu.GetRestaurant().GetName() != "Empty Kitchen" || len(emptyMenu.GetItems()) != 0 {
					t.Errorf("menu = %v", emptyMenu)
				}
			})

			t.Run("unknown restaurant is NotFound", func(t *testing.T) {
				_, err := menu(t, "01938a10-0000-7000-8000-00000000dead")
				wantCode(t, err, connect.CodeNotFound)
			})

			t.Run("malformed id is InvalidArgument", func(t *testing.T) {
				_, err := menu(t, "not-a-uuid")
				wantCode(t, err, connect.CodeInvalidArgument)
			})
		})
	}

	t.Run("body over the size cap is refused", func(t *testing.T) {
		// A valid request padded with JSON whitespace past the 4 KiB cap: only the body limit can reject it.
		body := `{"restaurant_id":"` + burgerID + `"` + strings.Repeat(" ", 4<<10) + `}`
		res, err := srv.Client().Post(srv.URL+catalogv1connect.CatalogServiceGetMenuProcedure, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		// Connect sends RESOURCE_EXHAUSTED as HTTP 429.
		if res.StatusCode != http.StatusTooManyRequests {
			t.Errorf("status = %d, want 429", res.StatusCode)
		}
	})

	t.Run("a database failure is Internal and hides the cause", func(t *testing.T) {
		// A missing table makes the queries fail inside Postgres, as a broken database would. The error's text names
		// the table, so it must not reach the client. This runs last: no other subtest is using the table.
		if _, err := pool.Exec(context.Background(), `ALTER TABLE catalog.restaurants RENAME TO restaurants_gone`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `ALTER TABLE catalog.restaurants_gone RENAME TO restaurants`)
		})
		client := catalogv1connect.NewCatalogServiceClient(srv.Client(), srv.URL)
		_, listErr := client.ListRestaurants(t.Context(), connect.NewRequest(&catalogv1.ListRestaurantsRequest{}))
		_, menuErr := client.GetMenu(t.Context(), connect.NewRequest(&catalogv1.GetMenuRequest{RestaurantId: burgerID}))
		for _, err := range []error{listErr, menuErr} {
			var connectErr *connect.Error
			if !errors.As(err, &connectErr) || connectErr.Code() != connect.CodeInternal || connectErr.Message() != "internal error" {
				t.Errorf("err = %v, want Internal with the bare message", err)
			}
		}
	})
}

func wantCode(t *testing.T, err error, want connect.Code) {
	t.Helper()
	var connectErr *connect.Error
	if !errors.As(err, &connectErr) || connectErr.Code() != want {
		t.Errorf("err = %v, want code %v", err, want)
	}
}
