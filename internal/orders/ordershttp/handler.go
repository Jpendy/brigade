// Package ordershttp is the orders transport (ADR-0003, ADR-0006): the Connect handler for
// brigade.orders.v1.OrderService, which speaks gRPC and JSON over HTTP (ADR-0008). It calls only the orders service's
// exported API, so it can't reach the database, and it is the only package that sees the orders' generated proto
// types.
package ordershttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/connecterr"
	ordersv1 "github.com/Jpendy/brigade/internal/gen/brigade/orders/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/orders/v1/ordersv1connect"
	"github.com/Jpendy/brigade/internal/orders"
)

// Limits at the trust boundary. Far above any real order, they keep one request from growing without bound.
const (
	maxBodyBytes = 64 << 10
	maxLines     = 50
	maxQuantity  = 99
)

// Register mounts the orders Connect service on mux. main builds s and calls this.
func Register(mux *http.ServeMux, s *orders.Service) {
	// A body over the cap is refused with RESOURCE_EXHAUSTED before it is decoded.
	mux.Handle(ordersv1connect.NewOrderServiceHandler(&handler{s: s}, connect.WithReadMaxBytes(maxBodyBytes)))
}

// handler implements the generated OrderServiceHandler interface: it checks the request's shape, converts proto
// messages to the service's types and back, and maps the service's errors to Connect codes in connectError.
// Business rules live in the service.
type handler struct {
	s *orders.Service
}

// The compiler checks that handler has every method of the proto service, with the right types.
var _ ordersv1connect.OrderServiceHandler = (*handler)(nil)

func (h *handler) PlaceOrder(
	ctx context.Context, req *connect.Request[ordersv1.PlaceOrderRequest],
) (*connect.Response[ordersv1.PlaceOrderResponse], error) {
	in, err := toPlaceOrder(req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	o, err := h.s.Place(ctx, in)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	return connect.NewResponse(&ordersv1.PlaceOrderResponse{Order: toOrder(o)}), nil
}

func (h *handler) GetOrder(
	ctx context.Context, req *connect.Request[ordersv1.GetOrderRequest],
) (*connect.Response[ordersv1.GetOrderResponse], error) {
	id, err := uuid.Parse(req.Msg.GetOrderId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid order_id"))
	}
	o, err := h.s.Get(ctx, id)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	return connect.NewResponse(&ordersv1.GetOrderResponse{Order: toOrder(o)}), nil
}

// toPlaceOrder checks the request's shape and converts it to the service's input type. Whether the restaurant can
// sell the items is the service's call.
func toPlaceOrder(req *ordersv1.PlaceOrderRequest) (orders.PlaceOrder, error) {
	customer, err := requiredID("customer_id", req.GetCustomerId())
	if err != nil {
		return orders.PlaceOrder{}, err
	}
	restaurant, err := requiredID("restaurant_id", req.GetRestaurantId())
	if err != nil {
		return orders.PlaceOrder{}, err
	}
	switch n := len(req.GetItems()); {
	case n == 0:
		return orders.PlaceOrder{}, errors.New("items must not be empty")
	case n > maxLines:
		return orders.PlaceOrder{}, errors.New("too many items")
	}
	in := orders.PlaceOrder{CustomerID: customer, RestaurantID: restaurant, Items: make([]orders.PlaceItem, 0, len(req.GetItems()))}
	for _, it := range req.GetItems() {
		id, err := requiredID("menu_item_id", it.GetMenuItemId())
		if err != nil {
			return orders.PlaceOrder{}, err
		}
		if q := it.GetQuantity(); q < 1 || q > maxQuantity {
			return orders.PlaceOrder{}, fmt.Errorf("quantity must be between 1 and %d", maxQuantity)
		}
		in.Items = append(in.Items, orders.PlaceItem{MenuItemID: id, Quantity: it.GetQuantity()})
	}
	return in, nil
}

// requiredID parses a UUID field. Empty and all-zero both count as missing.
func requiredID(field, s string) (uuid.UUID, error) {
	if s == "" {
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	id, err := uuid.Parse(s)
	switch {
	case err != nil:
		return uuid.Nil, fmt.Errorf("invalid %s", field)
	case id == uuid.Nil:
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	return id, nil
}

func toOrder(o orders.Order) *ordersv1.Order {
	out := &ordersv1.Order{
		Id:            o.ID.String(),
		CustomerId:    o.CustomerID.String(),
		RestaurantId:  o.RestaurantID.String(),
		SubtotalCents: o.SubtotalCents,
		CreatedAt:     timestamppb.New(o.CreatedAt),
		Items:         make([]*ordersv1.OrderLine, 0, len(o.Items)),
	}
	for _, l := range o.Items {
		out.Items = append(out.Items, &ordersv1.OrderLine{
			MenuItemId: l.MenuItemID.String(), Name: l.Name, UnitPriceCents: l.UnitPriceCents, Quantity: l.Quantity,
		})
	}
	return out
}

// connectError maps the service's errors to Connect codes, in one place for the domain (#25). Anything unexpected
// goes to connecterr.Internal, so its text never reaches the client.
func connectError(ctx context.Context, err error) error {
	var unavailable *orders.UnavailableError
	switch {
	case errors.Is(err, catalog.ErrRestaurantNotFound), errors.Is(err, orders.ErrOrderNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.As(err, &unavailable):
		ce := connect.NewError(connect.CodeFailedPrecondition, err)
		ids := make([]string, 0, len(unavailable.IDs))
		for _, id := range unavailable.IDs {
			ids = append(ids, id.String())
		}
		detail, derr := connect.NewErrorDetail(&ordersv1.UnavailableItems{MenuItemIds: ids})
		if derr != nil {
			return connecterr.Internal(ctx, derr)
		}
		ce.AddDetail(detail)
		return ce
	default:
		return connecterr.Internal(ctx, err)
	}
}
