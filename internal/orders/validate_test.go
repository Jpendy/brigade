package orders_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Jpendy/brigade/internal/orders"
)

// TestPlaceOrderShape covers the 400s: request shape and limits, checked before the service runs,
// so no database is needed (ADR-0001: test at the lowest level that can catch it).
func TestPlaceOrderShape(t *testing.T) {
	mux := http.NewServeMux()
	orders.Register(mux, nil, nil) // a 400 returns before the service touches the pool or the catalog

	base := `"customer_id":"` + customerID + `","restaurant_id":"` + burgerID + `"`
	line := `{"menu_item_id":"` + fries + `","quantity":1}`
	tooManyLines := `"items":[` + strings.TrimSuffix(strings.Repeat(line+",", 51), ",") + `]`
	// A valid order padded with JSON whitespace past the 64 KiB cap: only the body limit can reject it.
	oversized := `{` + base + `,` + items(fries, "1") + strings.Repeat(" ", 64<<10) + `}`

	tests := []struct {
		name string
		body string
	}{
		{"malformed JSON", `{"customer_id":`},
		{"unknown field", `{` + base + `,` + items(fries, "1") + `,"tip":5}`},
		{"missing customer", `{"restaurant_id":"` + burgerID + `",` + items(fries, "1") + `}`},
		{"missing restaurant", `{"customer_id":"` + customerID + `",` + items(fries, "1") + `}`},
		{"no items", `{` + base + `,"items":[]}`},
		{"too many lines", `{` + base + `,` + tooManyLines + `}`},
		{"missing menu item id", `{` + base + `,` + items("00000000-0000-0000-0000-000000000000", "1") + `}`},
		{"body over the size cap", oversized},
		{"zero quantity", `{` + base + `,` + items(fries, "0") + `}`},
		{"quantity over the cap", `{` + base + `,` + items(fries, "100") + `}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(tt.body)))
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want 400; body %s", rec.Code, rec.Body)
			}
		})
	}
}
