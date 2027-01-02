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

// ErrOrderNotFound means the customer has no order with the given ID. Another customer's order looks the same, so the
// answer doesn't reveal that it exists.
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
	queries *ordersdb.Queries
	catalog *catalog.Service
}

// New returns the orders service. It reads menu prices through catalogService, never catalog's tables.
func New(pool *pgxpool.Pool, catalogService *catalog.Service) *Service {
	return &Service{pool: pool, queries: ordersdb.New(pool), catalog: catalogService}
}

// Place prices the order from the menu and saves it. The transport has already checked
// the input's shape; whether the restaurant can sell the items is decided here.
func (s *Service) Place(ctx context.Context, req PlaceOrder) (Order, error) {
	ids := make([]uuid.UUID, 0, len(req.Items))
	for _, requested := range req.Items {
		ids = append(ids, requested.MenuItemID)
	}
	menu, err := s.catalog.AvailableItems(ctx, req.RestaurantID, ids)
	if err != nil {
		return Order{}, err
	}

	order := Order{CustomerID: req.CustomerID, RestaurantID: req.RestaurantID, Items: make([]Line, 0, len(req.Items))}
	var unavailable []uuid.UUID
	for _, requested := range req.Items {
		item, ok := menu[requested.MenuItemID]
		if !ok {
			unavailable = append(unavailable, requested.MenuItemID)
			continue
		}
		// The menu's current name and price are copied onto the line: this is the price the customer pays.
		order.Items = append(order.Items, Line{MenuItemID: item.ID, Name: item.Name, UnitPriceCents: item.PriceCents, Quantity: requested.Quantity})
		order.SubtotalCents += item.PriceCents * requested.Quantity
	}
	if len(unavailable) > 0 {
		return Order{}, &UnavailableError{IDs: unavailable}
	}
	return s.insert(ctx, order)
}

// insert saves the order and its lines in one transaction: all of it is saved, or none of it.
func (s *Service) insert(ctx context.Context, order Order) (Order, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, err
	}
	// Undoes everything on any early return. After a successful Commit, Rollback does nothing.
	defer func() { _ = tx.Rollback(ctx) }()
	queries := s.queries.WithTx(tx)

	row, err := queries.CreateOrder(ctx, ordersdb.CreateOrderParams{
		CustomerID:    order.CustomerID,
		RestaurantID:  order.RestaurantID,
		SubtotalCents: order.SubtotalCents,
	})
	if err != nil {
		return Order{}, err
	}
	for _, line := range order.Items {
		err := queries.CreateOrderItem(ctx, ordersdb.CreateOrderItemParams{
			OrderID:        row.ID,
			MenuItemID:     line.MenuItemID,
			Name:           line.Name,
			UnitPriceCents: line.UnitPriceCents,
			Quantity:       line.Quantity,
		})
		if err != nil {
			return Order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Order{}, err
	}
	order.ID, order.CreatedAt = row.ID, row.CreatedAt
	return order, nil
}

// Get returns the customer's order with its lines, or ErrOrderNotFound.
func (s *Service) Get(ctx context.Context, customerID uuid.UUID, orderID uuid.UUID) (Order, error) {
	row, err := s.queries.GetOrder(ctx, ordersdb.GetOrderParams{ID: orderID, CustomerID: customerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrOrderNotFound
	}
	if err != nil {
		return Order{}, err
	}
	lines, err := s.queries.ListOrderItems(ctx, orderID)
	if err != nil {
		return Order{}, err
	}
	order := Order{
		ID:            row.ID,
		CustomerID:    row.CustomerID,
		RestaurantID:  row.RestaurantID,
		SubtotalCents: row.SubtotalCents,
		CreatedAt:     row.CreatedAt,
		Items:         make([]Line, 0, len(lines)),
	}
	for _, line := range lines {
		order.Items = append(order.Items, Line(line)) // same fields: a column added to only one side won't compile
	}
	return order, nil
}

// List returns the customer's newest 50 orders with their lines, newest first. No orders is an empty list, not an error.
func (s *Service) List(ctx context.Context, customerID uuid.UUID) ([]Order, error) {
	rows, err := s.queries.ListOrders(ctx, customerID)
	if err != nil {
		return nil, err
	}
	orders := []Order{}

	positionByOrderID := make(map[uuid.UUID]int) // position in the orders slice
	for _, row := range rows {
		position, found := positionByOrderID[row.ID]
		if !found {
			position = len(orders) // where the append below puts it
			positionByOrderID[row.ID] = position
			orders = append(orders, Order{
				ID:            row.ID,
				CustomerID:    row.CustomerID,
				RestaurantID:  row.RestaurantID,
				SubtotalCents: row.SubtotalCents,
				CreatedAt:     row.CreatedAt,
			})
		}
		// Change the order inside the slice: items added to a copy of it would be lost.
		orders[position].Items = append(orders[position].Items, Line{
			MenuItemID:     row.MenuItemID,
			Name:           row.Name,
			UnitPriceCents: row.UnitPriceCents,
			Quantity:       row.Quantity,
		})
	}
	return orders, nil
}
