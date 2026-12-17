// Package cataloghttp is the catalog's HTTP transport (ADR-0003, ADR-0006). It calls only the catalog service's
// exported API, so it can't reach the database.
package cataloghttp

import (
	"errors"
	"net/http"

	"github.com/google/uuid"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/httpjson"
)

// Register adds the catalog's routes to mux. The catalog owns its routes; main builds c and calls this.
func Register(mux *http.ServeMux, c *catalog.Service) {
	h := &handler{c: c}
	mux.HandleFunc("GET /restaurants", h.listRestaurants)
	mux.HandleFunc("GET /restaurants/{id}/menu", h.getMenu)
}

// handler is the HTTP transport: it decodes requests, calls the service,
// and maps the result to JSON and status codes.
type handler struct {
	c *catalog.Service
}

// The response types are separate from the service's types, so the API and the domain can change independently.
type restaurantResponse struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type menuItemResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
}

func (h *handler) listRestaurants(w http.ResponseWriter, r *http.Request) {
	rs, err := h.c.Restaurants(r.Context())
	if err != nil {
		httpjson.ServerError(w, r, err)
		return
	}
	out := make([]restaurantResponse, 0, len(rs))
	for _, rest := range rs {
		out = append(out, restaurantResponse(rest)) // same fields; JSON tags don't count for a conversion
	}
	// An object, not a bare array, so cursor pagination (R10) can add next_cursor without breaking clients.
	httpjson.Write(w, r, http.StatusOK, map[string]any{"restaurants": out})
}

func (h *handler) getMenu(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.Error(w, r, http.StatusBadRequest, "invalid restaurant id")
		return
	}
	m, err := h.c.Menu(r.Context(), id)
	switch {
	case errors.Is(err, catalog.ErrRestaurantNotFound):
		httpjson.Error(w, r, http.StatusNotFound, "restaurant not found")
	case err != nil:
		httpjson.ServerError(w, r, err)
	default:
		items := make([]menuItemResponse, 0, len(m.Items))
		for _, it := range m.Items {
			items = append(items, menuItemResponse(it))
		}
		httpjson.Write(w, r, http.StatusOK, map[string]any{
			"restaurant": restaurantResponse(m.Restaurant),
			"items":      items,
		})
	}
}
