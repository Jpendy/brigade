// Package catalog owns what customers can browse and buy: restaurants and their menus.
// It owns the catalog Postgres schema. Its exported API is the service and the plain types below; catalogdb sits
// under internal/, so the compiler lets only this domain import it, and only this package uses it (ADR-0006).
package catalog

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog/internal/catalogdb"
)

// ErrRestaurantNotFound means no restaurant has the given ID.
var ErrRestaurantNotFound = errors.New("restaurant not found")

// Item is a menu item as other domains see it: what an order needs to price a line.
type Item struct {
	ID         uuid.UUID
	Name       string
	PriceCents int64
}

// Restaurant is a restaurant as customers browse it.
type Restaurant struct {
	ID   uuid.UUID
	Name string
}

// Menu is a restaurant and the items it sells now.
type Menu struct {
	Restaurant Restaurant
	Items      []MenuItem
}

// MenuItem is an item on a restaurant's menu.
type MenuItem struct {
	ID          uuid.UUID
	Name        string
	Description string
	PriceCents  int64
}

// Service is the catalog's service layer (ADR-0003, ADR-0006): plain Go types in and out, no HTTP or JSON.
// Its exported methods are the API that cataloghttp and other domains call.
type Service struct {
	queries *catalogdb.Queries
}

// New returns a Service that reads from pool.
func New(pool *pgxpool.Pool) *Service {
	return &Service{queries: catalogdb.New(pool)}
}

// AvailableItems returns the items in ids that belong to the restaurant and are available, keyed by ID.
// Items that don't exist, are unavailable or belong to another restaurant are left out; the caller decides what that means.
func (s *Service) AvailableItems(ctx context.Context, restaurantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Item, error) {
	if _, err := s.restaurant(ctx, restaurantID); err != nil {
		return nil, err
	}
	rows, err := s.queries.ListAvailableItemsByID(ctx, catalogdb.ListAvailableItemsByIDParams{RestaurantID: restaurantID, Ids: ids})
	if err != nil {
		return nil, err
	}
	items := make(map[uuid.UUID]Item, len(rows))
	for _, row := range rows {
		items[row.ID] = Item(row) // same fields: a column added to only one side won't compile
	}
	return items, nil
}

// Restaurants returns every restaurant.
func (s *Service) Restaurants(ctx context.Context) ([]Restaurant, error) {
	rows, err := s.queries.ListRestaurants(ctx)
	if err != nil {
		return nil, err
	}
	restaurants := make([]Restaurant, 0, len(rows))
	for _, row := range rows {
		restaurants = append(restaurants, Restaurant(row))
	}
	return restaurants, nil
}

// Menu returns the restaurant and its available items.
// Two queries, not a join: a missing restaurant is ErrRestaurantNotFound, and an empty menu is just empty.
func (s *Service) Menu(ctx context.Context, restaurantID uuid.UUID) (Menu, error) {
	restaurant, err := s.restaurant(ctx, restaurantID)
	if err != nil {
		return Menu{}, err
	}
	rows, err := s.queries.ListAvailableMenuItems(ctx, restaurantID)
	if err != nil {
		return Menu{}, err
	}
	menu := Menu{Restaurant: restaurant, Items: make([]MenuItem, 0, len(rows))}
	for _, row := range rows {
		menu.Items = append(menu.Items, MenuItem(row))
	}
	return menu, nil
}

func (s *Service) restaurant(ctx context.Context, id uuid.UUID) (Restaurant, error) {
	row, err := s.queries.GetRestaurant(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Restaurant{}, ErrRestaurantNotFound
	}
	if err != nil {
		return Restaurant{}, err
	}
	return Restaurant(row), nil
}
