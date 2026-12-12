// Package catalog owns what customers can browse and buy: restaurants and their menus.
// It owns the catalog Postgres schema, and only this package may import catalogdb (ADR-0002).
package catalog

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Jpendy/brigade/internal/catalog/catalogdb"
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
		serverError(w, err)
		return
	}
	out := make([]restaurant, 0, len(rows))
	for _, row := range rows {
		out = append(out, restaurant{ID: row.ID, Name: row.Name})
	}
	// An object, not a bare array, so cursor pagination (R10) can add next_cursor without breaking clients.
	writeJSON(w, http.StatusOK, map[string]any{"restaurants": out})
}

func (h *handler) getMenu(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid restaurant id"})
		return
	}
	// Two queries, not a join: a missing restaurant is a clean 404, and an empty menu stays a 200.
	rest, err := h.q.GetRestaurant(r.Context(), id)
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "restaurant not found"})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	rows, err := h.q.ListAvailableMenuItems(r.Context(), id)
	if err != nil {
		serverError(w, err)
		return
	}
	items := make([]menuItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, menuItem{ID: row.ID, Name: row.Name, Description: row.Description, PriceCents: row.PriceCents})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"restaurant": restaurant{ID: rest.ID, Name: rest.Name},
		"items":      items,
	})
}

func serverError(w http.ResponseWriter, err error) {
	// The cause goes to the log, not the response.
	slog.Error("catalog request failed", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal error"})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		slog.Error("write response", "err", err)
	}
}
