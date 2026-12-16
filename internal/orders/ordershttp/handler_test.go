package ordershttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/Jpendy/brigade/internal/catalog"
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
	unknownID     = "0193f000-0000-7000-8000-00000000dead"
	ordersPath    = "/orders"
)

type order struct {
	ID            string `json:"id"`
	CustomerID    string `json:"customer_id"`
	RestaurantID  string `json:"restaurant_id"`
	SubtotalCents int64  `json:"subtotal_cents"`
	CreatedAt     string `json:"created_at"`
	Items         []struct {
		MenuItemID     string `json:"menu_item_id"`
		Name           string `json:"name"`
		UnitPriceCents int64  `json:"unit_price_cents"`
		Quantity       int64  `json:"quantity"`
	} `json:"items"`
}

// items is the JSON "items" field with one line.
func items(id, qty string) string {
	return `"items":[{"menu_item_id":"` + id + `","quantity":` + qty + `}]`
}

func TestOrdersAPI(t *testing.T) {
	pool := testdb.Start(t)
	testdb.Seed(t, pool)

	mux := http.NewServeMux()
	ordershttp.Register(mux, orders.New(pool, catalog.New(pool)))
	do := func(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
		return rec
	}
	place := func(t *testing.T, body string) *httptest.ResponseRecorder {
		t.Helper()
		return do(t, http.MethodPost, ordersPath, body)
	}
	decode := func(t *testing.T, rec *httptest.ResponseRecorder) order {
		t.Helper()
		var o order
		if err := json.Unmarshal(rec.Body.Bytes(), &o); err != nil {
			t.Fatalf("decode: %v (body %q)", err, rec.Body)
		}
		return o
	}

	t.Run("places an order priced from the menu and reads it back", func(t *testing.T) {
		rec := place(t, `{"customer_id":"`+customerID+`","restaurant_id":"`+burgerID+`","items":[
			{"menu_item_id":"`+classicBurger+`","quantity":2},
			{"menu_item_id":"`+fries+`","quantity":1}]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body)
		}
		placed := decode(t, rec)
		if placed.CustomerID != customerID || placed.RestaurantID != burgerID {
			t.Errorf("customer %s, restaurant %s; want %s, %s", placed.CustomerID, placed.RestaurantID, customerID, burgerID)
		}
		if want := int64(2*1150 + 450); placed.SubtotalCents != want {
			t.Errorf("subtotal = %d, want %d", placed.SubtotalCents, want)
		}
		if got, want := rec.Header().Get("Location"), "/orders/"+placed.ID; got != want {
			t.Errorf("Location = %q, want %q", got, want)
		}
		if len(placed.Items) != 2 || placed.Items[0].Name != "Classic Burger" || placed.Items[0].UnitPriceCents != 1150 {
			t.Errorf("items = %+v, want Classic Burger at 1150 first", placed.Items)
		}

		rec = do(t, http.MethodGet, "/orders/"+placed.ID, "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET status = %d, want 200; body %s", rec.Code, rec.Body)
		}
		if got := decode(t, rec); !reflect.DeepEqual(got, placed) {
			t.Errorf("read back %+v, want the placed order %+v", got, placed)
		}
	})

	t.Run("keeps the price paid after the menu price changes", func(t *testing.T) {
		rec := place(t, `{"customer_id":"`+customerID+`","restaurant_id":"`+burgerID+`","items":[{"menu_item_id":"`+fries+`","quantity":1}]}`)
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201; body %s", rec.Code, rec.Body)
		}
		id := decode(t, rec).ID
		// Restore the seed price afterwards so other subtests see the menu as seeded.
		if _, err := pool.Exec(context.Background(), `UPDATE catalog.menu_items SET price_cents = 999 WHERE id = $1`, fries); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `UPDATE catalog.menu_items SET price_cents = 450 WHERE id = $1`, fries)
		})

		got := decode(t, do(t, http.MethodGet, "/orders/"+id, ""))
		if got.SubtotalCents != 450 || got.Items[0].UnitPriceCents != 450 {
			t.Errorf("subtotal %d, unit price %d; want 450 for both", got.SubtotalCents, got.Items[0].UnitPriceCents)
		}
	})

	t.Run("rejects what the menu can't sell", func(t *testing.T) {
		base := `"customer_id":"` + customerID + `","restaurant_id":"` + burgerID + `"`
		tests := []struct {
			name string
			body string
			want int
		}{
			{"unknown restaurant", `{"customer_id":"` + customerID + `","restaurant_id":"` + unknownID + `",` + items(fries, "1") + `}`, http.StatusNotFound},
			{"unknown item", `{` + base + `,` + items(unknownID, "1") + `}`, http.StatusUnprocessableEntity},
			{"unavailable item", `{` + base + `,` + items(truffleBurger, "1") + `}`, http.StatusUnprocessableEntity},
			{"another restaurant's item", `{` + base + `,` + items(tonkotsuRamen, "1") + `}`, http.StatusUnprocessableEntity},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if rec := place(t, tt.body); rec.Code != tt.want {
					t.Errorf("status = %d, want %d; body %s", rec.Code, tt.want, rec.Body)
				}
			})
		}
	})

	t.Run("422 names the items that can't be ordered", func(t *testing.T) {
		rec := place(t, `{"customer_id":"`+customerID+`","restaurant_id":"`+burgerID+`","items":[
			{"menu_item_id":"`+fries+`","quantity":1},
			{"menu_item_id":"`+truffleBurger+`","quantity":1}]}`)
		var body struct {
			MenuItemIDs []string `json:"menu_item_ids"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.MenuItemIDs) != 1 || body.MenuItemIDs[0] != truffleBurger {
			t.Errorf("menu_item_ids = %v, want [%s]", body.MenuItemIDs, truffleBurger)
		}
	})

	t.Run("a database failure is a 500 that hides the cause", func(t *testing.T) {
		// A cancelled context makes every query fail, as a lost database would.
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		for _, r := range []*http.Request{
			httptest.NewRequest(http.MethodPost, ordersPath, strings.NewReader(`{"customer_id":"`+customerID+`","restaurant_id":"`+burgerID+`",`+items(fries, "1")+`}`)),
			httptest.NewRequest(http.MethodGet, "/orders/"+unknownID, nil),
		} {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, r.WithContext(ctx))
			if rec.Code != http.StatusInternalServerError || rec.Body.String() != `{"error":"internal error"}`+"\n" {
				t.Errorf("%s %s: status %d, body %q; want 500 and the generic error", r.Method, r.URL.Path, rec.Code, rec.Body)
			}
		}
	})

	t.Run("GET errors", func(t *testing.T) {
		if rec := do(t, http.MethodGet, "/orders/not-a-uuid", ""); rec.Code != http.StatusBadRequest {
			t.Errorf("malformed id: status = %d, want 400", rec.Code)
		}
		if rec := do(t, http.MethodGet, "/orders/"+unknownID, ""); rec.Code != http.StatusNotFound {
			t.Errorf("unknown id: status = %d, want 404", rec.Code)
		}
	})
}
