package ordershttp_test

import (
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"

	ordersv1 "github.com/Jpendy/brigade/internal/gen/brigade/orders/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/orders/v1/ordersv1connect"
)

// TestPlaceOrderShape covers InvalidArgument: request shape and limits, checked before the service runs, so no
// database is needed (ADR-0001: test at the lowest level that can catch it).
func TestPlaceOrderShape(t *testing.T) {
	srv := startServer(t, as(customerID, nil)) // a shape error returns before the service is used

	tooMany := make([]*ordersv1.PlaceOrderItem, 51)
	for i := range tooMany {
		tooMany[i] = line(fries, 1)
	}
	noRestaurant := order("", line(fries, 1))

	tests := []struct {
		name string
		req  *ordersv1.PlaceOrderRequest
	}{
		{"missing restaurant", noRestaurant},
		// Nearly valid on purpose: "not-a-uuid" parses to the all-zero ID, which the next check would reject anyway.
		{"malformed restaurant", order("01938a10-0000-7000-8000-00000000000z", line(fries, 1))},
		{"no items", order(burgerID)},
		{"too many lines", order(burgerID, tooMany...)},
		{"all-zero menu item id", order(burgerID, line("00000000-0000-0000-0000-000000000000", 1))},
		{"zero quantity", order(burgerID, line(fries, 0))},
		{"quantity over the cap", order(burgerID, line(fries, 100))},
	}
	for name, opt := range protocols() {
		client := ordersv1connect.NewOrderServiceClient(srv.Client(), srv.URL, opt)
		t.Run(name, func(t *testing.T) {
			for _, testCase := range tests {
				t.Run(testCase.name, func(t *testing.T) {
					_, err := client.PlaceOrder(t.Context(), connect.NewRequest(testCase.req))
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
		if code := post(t, `{"restaurant_id":`); code != http.StatusBadRequest {
			t.Errorf("status = %d, want 400", code)
		}
	})
	t.Run("body over the size cap is refused", func(t *testing.T) {
		// A valid order padded with JSON whitespace past the 64 KiB cap: only the body limit can reject it.
		body := `{"restaurant_id":"` + burgerID +
			`","items":[{"menu_item_id":"` + fries + `","quantity":1}]` + strings.Repeat(" ", 64<<10) + `}`
		// Connect sends RESOURCE_EXHAUSTED as HTTP 429.
		if code := post(t, body); code != http.StatusTooManyRequests {
			t.Errorf("status = %d, want 429", code)
		}
	})
}
