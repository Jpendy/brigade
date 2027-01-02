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

	"github.com/Jpendy/brigade/internal/auth"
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

// Register mounts the orders Connect service on mux. main builds service and calls this.
func Register(mux *http.ServeMux, service *orders.Service) {
	// A body over the cap is refused with RESOURCE_EXHAUSTED before it is decoded.
	mux.Handle(ordersv1connect.NewOrderServiceHandler(&handler{orders: service}, connect.WithReadMaxBytes(maxBodyBytes)))
}

// handler implements the generated OrderServiceHandler interface: it checks the request's shape, converts proto
// messages to the service's types and back, and maps the service's errors to Connect codes in connectError.
// Business rules live in the service.
type handler struct {
	orders *orders.Service
}

// The compiler checks that handler has every method of the proto service, with the right types.
var _ ordersv1connect.OrderServiceHandler = (*handler)(nil)

func (h *handler) PlaceOrder(
	ctx context.Context, req *connect.Request[ordersv1.PlaceOrderRequest],
) (*connect.Response[ordersv1.PlaceOrderResponse], error) {
	caller, err := auth.CallerFrom(ctx)
	if err != nil {
		return nil, connecterr.Internal(ctx, err)
	}
	input, err := toPlaceOrder(caller.ID, req.Msg)
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, err)
	}
	order, err := h.orders.Place(ctx, input)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	return connect.NewResponse(&ordersv1.PlaceOrderResponse{Order: toOrder(order)}), nil
}

func (h *handler) GetOrder(
	ctx context.Context, req *connect.Request[ordersv1.GetOrderRequest],
) (*connect.Response[ordersv1.GetOrderResponse], error) {
	caller, err := auth.CallerFrom(ctx)
	if err != nil {
		return nil, connecterr.Internal(ctx, err)
	}
	id, err := uuid.Parse(req.Msg.GetOrderId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid order_id"))
	}
	order, err := h.orders.Get(ctx, caller.ID, id)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	return connect.NewResponse(&ordersv1.GetOrderResponse{Order: toOrder(order)}), nil
}

func (h *handler) ListOrders(ctx context.Context, _ *connect.Request[ordersv1.ListOrdersRequest],
) (*connect.Response[ordersv1.ListOrdersResponse], error) {
	caller, err := auth.CallerFrom(ctx)
	if err != nil {
		return nil, connecterr.Internal(ctx, err)
	}
	customerOrders, err := h.orders.List(ctx, caller.ID)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	protoOrders := make([]*ordersv1.Order, 0, len(customerOrders))
	for _, order := range customerOrders {
		protoOrders = append(protoOrders, toOrder(order))
	}
	return connect.NewResponse(&ordersv1.ListOrdersResponse{Orders: protoOrders}), nil
}

// toPlaceOrder checks the request's shape and converts it to the service's input type, for the customer
// the access token names. Whether the restaurant can sell the items is the service's call.
func toPlaceOrder(customer uuid.UUID, req *ordersv1.PlaceOrderRequest) (orders.PlaceOrder, error) {
	restaurant, err := requiredID("restaurant_id", req.GetRestaurantId())
	if err != nil {
		return orders.PlaceOrder{}, err
	}
	switch count := len(req.GetItems()); {
	case count == 0:
		return orders.PlaceOrder{}, errors.New("items must not be empty")
	case count > maxLines:
		return orders.PlaceOrder{}, errors.New("too many items")
	}
	input := orders.PlaceOrder{CustomerID: customer, RestaurantID: restaurant, Items: make([]orders.PlaceItem, 0, len(req.GetItems()))}
	for _, item := range req.GetItems() {
		id, err := requiredID("menu_item_id", item.GetMenuItemId())
		if err != nil {
			return orders.PlaceOrder{}, err
		}
		if quantity := item.GetQuantity(); quantity < 1 || quantity > maxQuantity {
			return orders.PlaceOrder{}, fmt.Errorf("quantity must be between 1 and %d", maxQuantity)
		}
		input.Items = append(input.Items, orders.PlaceItem{MenuItemID: id, Quantity: item.GetQuantity()})
	}
	return input, nil
}

// requiredID parses a UUID field. Empty and all-zero both count as missing.
func requiredID(field string, value string) (uuid.UUID, error) {
	if value == "" {
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	id, err := uuid.Parse(value)
	switch {
	case err != nil:
		return uuid.Nil, fmt.Errorf("invalid %s", field)
	case id == uuid.Nil:
		return uuid.Nil, fmt.Errorf("%s is required", field)
	}
	return id, nil
}

func toOrder(order orders.Order) *ordersv1.Order {
	msg := &ordersv1.Order{
		Id:            order.ID.String(),
		CustomerId:    order.CustomerID.String(),
		RestaurantId:  order.RestaurantID.String(),
		SubtotalCents: order.SubtotalCents,
		CreatedAt:     timestamppb.New(order.CreatedAt),
		Items:         make([]*ordersv1.OrderLine, 0, len(order.Items)),
	}
	for _, line := range order.Items {
		msg.Items = append(msg.Items, &ordersv1.OrderLine{
			MenuItemId: line.MenuItemID.String(), Name: line.Name, UnitPriceCents: line.UnitPriceCents, Quantity: line.Quantity,
		})
	}
	return msg
}

// connectError maps the service's errors to Connect codes, in one place for the domain (#25). Anything unexpected
// goes to connecterr.Internal, so its text never reaches the client.
func connectError(ctx context.Context, err error) error {
	var unavailable *orders.UnavailableError
	switch {
	case errors.Is(err, catalog.ErrRestaurantNotFound), errors.Is(err, orders.ErrOrderNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	case errors.As(err, &unavailable):
		connectErr := connect.NewError(connect.CodeFailedPrecondition, err)
		ids := make([]string, 0, len(unavailable.IDs))
		for _, id := range unavailable.IDs {
			ids = append(ids, id.String())
		}
		detail, derr := connect.NewErrorDetail(&ordersv1.UnavailableItems{MenuItemIds: ids})
		if derr != nil {
			return connecterr.Internal(ctx, derr)
		}
		connectErr.AddDetail(detail)
		return connectErr
	default:
		return connecterr.Internal(ctx, err)
	}
}
