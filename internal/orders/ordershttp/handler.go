// Package ordershttp is the orders HTTP transport (ADR-0003, ADR-0006). It calls only the orders service's
// exported API, so it can't reach the database.
package ordershttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/httpjson"
	"github.com/Jpendy/brigade/internal/orders"
)

// Limits at the trust boundary. Far above any real order, they keep one request from growing without bound.
const (
	maxBodyBytes = 64 << 10
	maxLines     = 50
	maxQuantity  = 99
)

// Register adds the orders routes to mux. main builds s and calls this.
func Register(mux *http.ServeMux, s *orders.Service) {
	h := &handler{s: s}
	mux.HandleFunc("POST /orders", h.post)
	mux.HandleFunc("GET /orders/{id}", h.get)
}

// handler is the HTTP transport: it decodes and checks requests, calls the service,
// and maps the result to JSON and status codes. Business rules live in the service.
type handler struct {
	s *orders.Service
}

// placeRequest is the POST /orders body. Customer ID comes from the client until auth (JWT) lands.
type placeRequest struct {
	CustomerID   uuid.UUID `json:"customer_id"`
	RestaurantID uuid.UUID `json:"restaurant_id"`
	Items        []struct {
		MenuItemID uuid.UUID `json:"menu_item_id"`
		Quantity   int64     `json:"quantity"`
	} `json:"items"`
}

// validate checks the request's shape. Whether the restaurant can sell the items is the service's call.
func (req placeRequest) validate() string {
	switch {
	case req.CustomerID == uuid.Nil:
		return "customer_id is required"
	case req.RestaurantID == uuid.Nil:
		return "restaurant_id is required"
	case len(req.Items) == 0:
		return "items must not be empty"
	case len(req.Items) > maxLines:
		return "too many items"
	}
	for _, it := range req.Items {
		if it.MenuItemID == uuid.Nil {
			return "menu_item_id is required"
		}
		if it.Quantity < 1 || it.Quantity > maxQuantity {
			return fmt.Sprintf("quantity must be between 1 and %d", maxQuantity)
		}
	}
	return ""
}

// toPlaceOrder converts the HTTP body to the service's input type.
func (req placeRequest) toPlaceOrder() orders.PlaceOrder {
	in := orders.PlaceOrder{CustomerID: req.CustomerID, RestaurantID: req.RestaurantID, Items: make([]orders.PlaceItem, 0, len(req.Items))}
	for _, it := range req.Items {
		in.Items = append(in.Items, orders.PlaceItem(it))
	}
	return in
}

// orderResponse is the JSON shape of an order, separate from the service's type so the API
// and the domain can change independently.
type orderResponse struct {
	ID            uuid.UUID      `json:"id"`
	CustomerID    uuid.UUID      `json:"customer_id"`
	RestaurantID  uuid.UUID      `json:"restaurant_id"`
	SubtotalCents int64          `json:"subtotal_cents"`
	CreatedAt     time.Time      `json:"created_at"`
	Items         []lineResponse `json:"items"`
}

type lineResponse struct {
	MenuItemID     uuid.UUID `json:"menu_item_id"`
	Name           string    `json:"name"`
	UnitPriceCents int64     `json:"unit_price_cents"`
	Quantity       int64     `json:"quantity"`
}

func toResponse(o orders.Order) orderResponse {
	out := orderResponse{
		ID:            o.ID,
		CustomerID:    o.CustomerID,
		RestaurantID:  o.RestaurantID,
		SubtotalCents: o.SubtotalCents,
		CreatedAt:     o.CreatedAt,
		Items:         make([]lineResponse, 0, len(o.Items)),
	}
	for _, l := range o.Items {
		out.Items = append(out.Items, lineResponse(l)) // same fields; JSON tags don't count for a conversion
	}
	return out
}

func (h *handler) post(w http.ResponseWriter, r *http.Request) {
	var req placeRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		httpjson.Error(w, r, http.StatusBadRequest, "invalid request body")
		return
	}
	if msg := req.validate(); msg != "" {
		httpjson.Error(w, r, http.StatusBadRequest, msg)
		return
	}

	o, err := h.s.Place(r.Context(), req.toPlaceOrder())
	var unavailable *orders.UnavailableError
	switch {
	case errors.Is(err, catalog.ErrRestaurantNotFound):
		httpjson.Error(w, r, http.StatusNotFound, "restaurant not found")
	case errors.As(err, &unavailable):
		httpjson.Write(w, r, http.StatusUnprocessableEntity, map[string]any{
			"error":         unavailable.Error(),
			"menu_item_ids": unavailable.IDs,
		})
	case err != nil:
		httpjson.ServerError(w, r, err)
	default:
		w.Header().Set("Location", "/orders/"+o.ID.String())
		httpjson.Write(w, r, http.StatusCreated, toResponse(o))
	}
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.Error(w, r, http.StatusBadRequest, "invalid order id")
		return
	}
	o, err := h.s.Get(r.Context(), id)
	switch {
	case errors.Is(err, orders.ErrOrderNotFound):
		httpjson.Error(w, r, http.StatusNotFound, "order not found")
	case err != nil:
		httpjson.ServerError(w, r, err)
	default:
		httpjson.Write(w, r, http.StatusOK, toResponse(o))
	}
}
