// Package catalog owns what customers can browse and buy: restaurants and their menus.
// It owns the catalog Postgres schema, and only this package may import catalogdb (ADR-0002).
package catalog

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Jpendy/brigade/internal/catalog/catalogdb"
	"github.com/Jpendy/brigade/internal/httpjson"
)

// Register adds the catalog's routes to mux. The catalog owns its routes; main only calls this.
func Register(mux *http.ServeMux, db catalogdb.DBTX) {
	h := &handler{q: catalogdb.New(db)}
	mux.HandleFunc("GET /restaurants", h.listRestaurants)
	mux.HandleFunc("GET /restaurants/{id}/menu", h.getMenu)
}

type handler struct {
	q *catalogdb.Queries
}

// The response types are separate from the generated rows, so the API and the schema can change independently.
type restaurant struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

type menuItem struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description"`
	PriceCents  int64     `json:"price_cents"`
}

func (h *handler) listRestaurants(w http.ResponseWriter, r *http.Request) {
	rows, err := h.q.ListRestaurants(r.Context())
	if err != nil {
		httpjson.ServerError(w, r, err)
		return
	}
	out := make([]restaurant, 0, len(rows))
	for _, row := range rows {
		out = append(out, restaurant{ID: row.ID, Name: row.Name})
	}
	// An object, not a bare array, so cursor pagination (R10) can add next_cursor without breaking clients.
	httpjson.Write(w, http.StatusOK, map[string]any{"restaurants": out})
}

func (h *handler) getMenu(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.Error(w, http.StatusBadRequest, "invalid restaurant id")
		return
	}
	// Two queries, not a join: a missing restaurant is a clean 404, and an empty menu stays a 200.
	rest, err := h.q.GetRestaurant(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		httpjson.Error(w, http.StatusNotFound, "restaurant not found")
		return
	}
	if err != nil {
		httpjson.ServerError(w, r, err)
		return
	}
	rows, err := h.q.ListAvailableMenuItems(r.Context(), id)
	if err != nil {
		httpjson.ServerError(w, r, err)
		return
	}
	items := make([]menuItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, menuItem{ID: row.ID, Name: row.Name, Description: row.Description, PriceCents: row.PriceCents})
	}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"restaurant": restaurant{ID: rest.ID, Name: rest.Name},
		"items":      items,
	})
}
