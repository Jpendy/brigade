package catalog

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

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

// Catalog is the catalog's Go API for other domains. They call it instead of
// importing catalogdb, which only this package may use (ADR-0002).
type Catalog struct {
	q *catalogdb.Queries
}

// New returns a Catalog that reads from db.
func New(db catalogdb.DBTX) *Catalog {
	return &Catalog{q: catalogdb.New(db)}
}

// AvailableItems returns the items in ids that belong to the restaurant and are available, keyed by ID.
// Items that don't exist, are unavailable or belong to another restaurant are left out; the caller decides what that means.
func (c *Catalog) AvailableItems(ctx context.Context, restaurantID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Item, error) {
	if _, err := c.q.GetRestaurant(ctx, restaurantID); errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRestaurantNotFound
	} else if err != nil {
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
