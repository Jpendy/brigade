// Package orders owns the orders customers place and the lines in them.
// It owns the orders Postgres schema. Its exported API is the service and the plain types below; ordersdb sits
// under internal/, so the compiler lets only this domain import it, and only this package uses it (ADR-0006).
package orders

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/orders/internal/ordersdb"
)

// ErrOrderNotFound means no order has the given ID.
var ErrOrderNotFound = errors.New("order not found")

// UnavailableError lists the requested menu items the restaurant can't sell:
// missing, unavailable, or on another restaurant's menu.
type UnavailableError struct {
	IDs []uuid.UUID
}

func (e *UnavailableError) Error() string { return "menu items not available from this restaurant" }

// PlaceOrder is what a customer asks for. Prices aren't in it: they come from the menu.
type PlaceOrder struct {
	CustomerID   uuid.UUID
	RestaurantID uuid.UUID
	Items        []PlaceItem
}

// PlaceItem is one requested line: a menu item and how many.
type PlaceItem struct {
	MenuItemID uuid.UUID
	Quantity   int64
}

// Order is a placed order, priced at placement.
type Order struct {
	ID            uuid.UUID
	CustomerID    uuid.UUID
	RestaurantID  uuid.UUID
	SubtotalCents int64
	CreatedAt     time.Time
	Items         []Line
}

// Line is one item in an order, with the name and price copied from the menu at placement.
type Line struct {
	MenuItemID     uuid.UUID
	Name           string
	UnitPriceCents int64
	Quantity       int64
}

// Service is the orders service layer. Its exported methods are the API that ordershttp, and later
// other transports and domains, call.
type Service struct {
	pool    *pgxpool.Pool
	q       *ordersdb.Queries
	catalog *catalog.Service
}

// New returns the orders service. It reads menu prices through cat, never catalog's tables.
func New(pool *pgxpool.Pool, cat *catalog.Service) *Service {
	return &Service{pool: pool, q: ordersdb.New(pool), catalog: cat}
}

// Place prices the order from the menu and saves it. The transport has already checked
// the input's shape; whether the restaurant can sell the items is decided here.
func (s *Service) Place(ctx context.Context, req PlaceOrder) (Order, error) {
	ids := make([]uuid.UUID, 0, len(req.Items))
	for _, it := range req.Items {
		ids = append(ids, it.MenuItemID)
	}
	menu, err := s.catalog.AvailableItems(ctx, req.RestaurantID, ids)
	if err != nil {
		return Order{}, err
	}

	o := Order{CustomerID: req.CustomerID, RestaurantID: req.RestaurantID, Items: make([]Line, 0, len(req.Items))}
	var unavailable []uuid.UUID
	for _, it := range req.Items {
		item, ok := menu[it.MenuItemID]
		if !ok {
			unavailable = append(unavailable, it.MenuItemID)
			continue
		}
		// The menu's current name and price are copied onto the line: this is the price the customer pays.
		o.Items = append(o.Items, Line{MenuItemID: item.ID, Name: item.Name, UnitPriceCents: item.PriceCents, Quantity: it.Quantity})
		o.SubtotalCents += item.PriceCents * it.Quantity
	}
	if len(unavailable) > 0 {
		return Order{}, &UnavailableError{IDs: unavailable}
	}
	return s.insert(ctx, o)
}

// insert saves the order and its lines in one transaction: all of it is saved, or none of it.
func (s *Service) insert(ctx context.Context, o Order) (Order, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	// Undoes everything on any early return. After a successful Commit, Rollback does nothing.
	defer func() { _ = tx.Rollback(ctx) }()
	q := s.q.WithTx(tx)

	row, err := q.CreateOrder(ctx, ordersdb.CreateOrderParams{
		CustomerID:    o.CustomerID,
		RestaurantID:  o.RestaurantID,
		SubtotalCents: o.SubtotalCents,
	})
	if err != nil {
		return Order{}, err
	}
	for _, l := range o.Items {
		err := q.CreateOrderItem(ctx, ordersdb.CreateOrderItemParams{
			OrderID:        row.ID,
			MenuItemID:     l.MenuItemID,
			Name:           l.Name,
			UnitPriceCents: l.UnitPriceCents,
			Quantity:       l.Quantity,
		})
		if err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	o.ID, o.CreatedAt = row.ID, row.CreatedAt
	return o, nil
}

// Get returns the order with its lines, or ErrOrderNotFound.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (Order, error) {
	row, err := s.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrOrderNotFound
	}
	if err != nil {
		return Order{}, err
	}
	lines, err := s.q.ListOrderItems(ctx, id)
	if err != nil {
		return Order{}, err
	}
	o := Order{
		ID:            row.ID,
		CustomerID:    row.CustomerID,
		RestaurantID:  row.RestaurantID,
		SubtotalCents: row.SubtotalCents,
		CreatedAt:     row.CreatedAt,
		Items:         make([]Line, 0, len(lines)),
	}
	for _, l := range lines {
		o.Items = append(o.Items, Line(l)) // same fields: a column added to only one side won't compile
	}
	return o, nil
}
