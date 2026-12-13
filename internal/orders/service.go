// Package orders owns the orders customers place and the lines in them.
// It owns the orders Postgres schema, and only service.go may import ordersdb (ADR-0002, ADR-0003).
package orders

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/orders/ordersdb"
)

var errOrderNotFound = errors.New("order not found")

// unavailableError lists the requested menu items the restaurant can't sell:
// missing, unavailable, or on another restaurant's menu.
type unavailableError struct {
	ids []uuid.UUID
}

func (e *unavailableError) Error() string { return "menu items not available from this restaurant" }

// The service layer: business rules and transactions, in plain Go types with no HTTP or JSON in them,
// so any transport (HTTP now; gRPC or a Kafka consumer later) can call it. The handler is the HTTP transport.

// placeOrder is what a customer asks for. Prices aren't in it: they come from the menu.
type placeOrder struct {
	CustomerID   uuid.UUID
	RestaurantID uuid.UUID
	Items        []placeItem
}

type placeItem struct {
	MenuItemID uuid.UUID
	Quantity   int64
}

type order struct {
	ID            uuid.UUID
	CustomerID    uuid.UUID
	RestaurantID  uuid.UUID
	SubtotalCents int64
	CreatedAt     time.Time
	Items         []line
}

type line struct {
	MenuItemID     uuid.UUID
	Name           string
	UnitPriceCents int64
	Quantity       int64
}

// Service is the orders service layer. It is exported so main can build it and pass it to Register;
// its methods stay unexported until another domain needs one.
type Service struct {
	pool    *pgxpool.Pool
	q       *ordersdb.Queries
	catalog *catalog.Catalog
}

// New returns the orders service. It reads menu prices through cat, never catalog's tables.
func New(pool *pgxpool.Pool, cat *catalog.Catalog) *Service {
	return &Service{pool: pool, q: ordersdb.New(pool), catalog: cat}
}

// place prices the order from the menu and saves it. The transport has already checked
// the input's shape; whether the restaurant can sell the items is decided here.
func (s *Service) place(ctx context.Context, req placeOrder) (order, error) {
	ids := make([]uuid.UUID, 0, len(req.Items))
	for _, it := range req.Items {
		ids = append(ids, it.MenuItemID)
	}
	menu, err := s.catalog.AvailableItems(ctx, req.RestaurantID, ids)
	if err != nil {
		return order{}, err
	}

	o := order{CustomerID: req.CustomerID, RestaurantID: req.RestaurantID, Items: make([]line, 0, len(req.Items))}
	var unavailable []uuid.UUID
	for _, it := range req.Items {
		item, ok := menu[it.MenuItemID]
		if !ok {
			unavailable = append(unavailable, it.MenuItemID)
			continue
		}
		// The menu's current name and price are copied onto the line: this is the price the customer pays.
		o.Items = append(o.Items, line{MenuItemID: item.ID, Name: item.Name, UnitPriceCents: item.PriceCents, Quantity: it.Quantity})
		o.SubtotalCents += item.PriceCents * it.Quantity
	}
	if len(unavailable) > 0 {
		return order{}, &unavailableError{ids: unavailable}
	}
	return s.insert(ctx, o)
}

// insert saves the order and its lines in one transaction: all of it is saved, or none of it.
func (s *Service) insert(ctx context.Context, o order) (order, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return order{}, err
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
		return order{}, err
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
			return order{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return order{}, err
	}
	o.ID, o.CreatedAt = row.ID, row.CreatedAt
	return o, nil
}

func (s *Service) get(ctx context.Context, id uuid.UUID) (order, error) {
	row, err := s.q.GetOrder(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return order{}, errOrderNotFound
	}
	if err != nil {
		return order{}, err
	}
	lines, err := s.q.ListOrderItems(ctx, id)
	if err != nil {
		return order{}, err
	}
	o := order{
		ID:            row.ID,
		CustomerID:    row.CustomerID,
		RestaurantID:  row.RestaurantID,
		SubtotalCents: row.SubtotalCents,
		CreatedAt:     row.CreatedAt,
		Items:         make([]line, 0, len(lines)),
	}
	for _, l := range lines {
		o.Items = append(o.Items, line(l)) // same fields: a column added to only one side won't compile
	}
	return o, nil
}
