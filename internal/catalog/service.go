// Package catalog owns what customers can browse and buy: restaurants and their menus.
// It owns the catalog Postgres schema, and only service.go may import catalogdb (ADR-0002, ADR-0003).
package catalog

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog/catalogdb"
)

// ErrRestaurantNotFound means no restaurant has the given ID.
var ErrRestaurantNotFound = errors.New("restaurant not found")

// Item is a menu item as other domains see it: what an order needs to price a line.
type Item struct {
	ID         uuid.UUID
	Name       string
	PriceCents int64
}

type restaurant struct {
	ID   uuid.UUID
	Name string
}

type menu struct {
	Restaurant restaurant
	Items      []menuItem
}

type menuItem struct {
	ID          uuid.UUID
	Name        string
	Description string
	PriceCents  int64
}

// Catalog is the catalog's service layer (ADR-0003): plain Go types in and out, no HTTP or JSON.
// Its exported methods are the Go API other domains call instead of importing catalogdb;
// the unexported ones serve this package's handler.
type Catalog struct {
	q *catalogdb.Queries
}

// New returns a Catalog that reads from pool.
func New(pool *pgxpool.Pool) *Catalog {
	return &Catalog{q: catalogdb.New(pool)}
}

// AvailableItems returns the items in ids that belong to the restaurant and are available, keyed by ID.
// Items that don't exist, are unavailable or belong to another restaurant are left out; the caller decides what that means.
func (c *Catalog) AvailableItems(ctx context.Context, restaurantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Item, error) {
	if _, err := c.restaurant(ctx, restaurantID); err != nil {
		return nil, err
	}
	rows, err := c.q.ListAvailableItemsByID(ctx, catalogdb.ListAvailableItemsByIDParams{RestaurantID: restaurantID, Ids: ids})
	if err != nil {
		return nil, err
	}
	items := make(map[uuid.UUID]Item, len(rows))
	for _, row := range rows {
		items[row.ID] = Item(row) // same fields: a column added to only one side won't compile
	}
	return items, nil
}

func (c *Catalog) restaurants(ctx context.Context) ([]restaurant, error) {
	rows, err := c.q.ListRestaurants(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]restaurant, 0, len(rows))
	for _, row := range rows {
		out = append(out, restaurant(row))
	}
	return out, nil
}

// menu returns the restaurant and its available items.
// Two queries, not a join: a missing restaurant is ErrRestaurantNotFound, and an empty menu is just empty.
func (c *Catalog) menu(ctx context.Context, restaurantID uuid.UUID) (menu, error) {
	r, err := c.restaurant(ctx, restaurantID)
	if err != nil {
		return menu{}, err
	}
	rows, err := c.q.ListAvailableMenuItems(ctx, restaurantID)
	if err != nil {
		return menu{}, err
	}
	m := menu{Restaurant: r, Items: make([]menuItem, 0, len(rows))}
	for _, row := range rows {
		m.Items = append(m.Items, menuItem(row))
	}
	return m, nil
}

func (c *Catalog) restaurant(ctx context.Context, id uuid.UUID) (restaurant, error) {
	row, err := c.q.GetRestaurant(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return restaurant{}, ErrRestaurantNotFound
	}
	if err != nil {
		return restaurant{}, err
	}
	return restaurant(row), nil
}
