package ordershttp_test

import (
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"

	ordersv1 "github.com/Jpendy/brigade/internal/gen/brigade/orders/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/orders/v1/ordersv1connect"
	"github.com/Jpendy/brigade/internal/orders/ordershttp"
)

// TestPlaceOrderShape covers InvalidArgument: request shape and limits, checked before the service runs, so no
// database is needed (ADR-0001: test at the lowest level that can catch it).
func TestPlaceOrderShape(t *testing.T) {
	mux := http.NewServeMux()
	ordershttp.Register(mux, nil) // a shape error returns before the service is used
	srv := startServer(t, mux)

	tooMany := make([]*ordersv1.PlaceOrderItem, 51)
	for i := range tooMany {
		tooMany[i] = line(fries, 1)
	}
	noCustomer := order(burgerID, line(fries, 1))
	noCustomer.CustomerId = ""
	noRestaurant := order("", line(fries, 1))
	badCustomer := order(burgerID, line(fries, 1))
	badCustomer.CustomerId = "not-a-uuid"

	tests := []struct {
		name string
		req  *ordersv1.PlaceOrderRequest
	}{
		{"missing customer", noCustomer},
		{"malformed customer", badCustomer},
		{"missing restaurant", noRestaurant},
		{"no items", order(burgerID)},
		{"too many lines", order(burgerID, tooMany...)},
		{"all-zero menu item id", order(burgerID, line("00000000-0000-0000-0000-000000000000", 1))},
		{"zero quantity", order(burgerID, line(fries, 0))},
		{"quantity over the cap", order(burgerID, line(fries, 100))},
	}
	for name, opt := range protocols() {
		client := ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL, opt)
		t.Run(name, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					_, err := client.PlaceOrder(t.Context(), connect.NewRequest(tt.req))
					wantCode(t, err, connect.CodeInvalidArgument)
				})
			}
		})
	}

	// Raw JSON over HTTP, as curl sends it: what a generated client can't produce.
	path := srv.URL + ordersv1connect.OrderServicePlaceOrderProcedure
	post := func(t *testing.T, body string) int {
		t.Helper()
		res, err := srv.Client().Post(path, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	t.Run("malformed JSON is 400", func(t *testing.T) {
		if code := post(t, `{"customer_id":`); code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", code)
		}
	})
	t.Run("body over the size cap is refused", func(t *testing.T) {
		// A valid order padded with JSON whitespace past the 64 KiB cap: only the body limit can reject it.
		body := `{"customer_id":"` + customerID + `","restaurant_id":"` + burgerID +
			`","items":[{"menu_item_id":"` + fries + `","quantity":1}]` + strings.Repeat(" ", 64<<10) + `}`
		// Connect sends RESOURCE_EXHAUSTED as HTTP 429.
		if code := post(t, body); code != http.StatusTooManyRequests {
			t.Errorf("status = %d, want 429", code)
		}
	})
}
