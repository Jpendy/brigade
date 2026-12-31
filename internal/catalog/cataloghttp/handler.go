// Package cataloghttp is the catalog's transport (ADR-0003, ADR-0006): the Connect handler for
// brigade.catalog.v1.CatalogService, which speaks gRPC and JSON over HTTP (ADR-0008). It calls only the catalog
// service's exported API, so it can't reach the database, and it is the only package that sees the catalog's
// generated proto types.
package cataloghttp

import (
	"context"
	"errors"
	"net/http"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	"github.com/Jpendy/brigade/internal/catalog"
	"github.com/Jpendy/brigade/internal/connecterr"
	catalogv1 "github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1"
	"github.com/Jpendy/brigade/internal/gen/brigade/catalog/v1/catalogv1connect"
)

// maxBodyBytes caps a request at the trust boundary. The catalog's requests are empty or hold one ID; without a cap
// connect-go reads (and decompresses) a message of any size.
const maxBodyBytes = 4 << 10

// Register mounts the catalog's Connect service on mux. The catalog owns its routes; main builds service and calls this.
func Register(mux *http.ServeMux, service *catalog.Service) {
	// A body over the cap is refused with RESOURCE_EXHAUSTED before it is decoded.
	mux.Handle(catalogv1connect.NewCatalogServiceHandler(&handler{catalog: service}, connect.WithReadMaxBytes(maxBodyBytes)))
}

// handler implements the generated CatalogServiceHandler interface: it converts proto messages to the service's
// types and back, and maps the service's errors to Connect codes in connectError.
type handler struct {
	catalog *catalog.Service
}

// The compiler checks that handler has every method of the proto service, with the right types.
var _ catalogv1connect.CatalogServiceHandler = (*handler)(nil)

func (h *handler) ListRestaurants(
	ctx context.Context, _ *connect.Request[catalogv1.ListRestaurantsRequest],
) (*connect.Response[catalogv1.ListRestaurantsResponse], error) {
	restaurants, err := h.catalog.Restaurants(ctx)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	resp := &catalogv1.ListRestaurantsResponse{Restaurants: make([]*catalogv1.Restaurant, 0, len(restaurants))}
	for _, restaurant := range restaurants {
		resp.Restaurants = append(resp.Restaurants, toRestaurant(restaurant))
	}
	return connect.NewResponse(resp), nil
}

func (h *handler) GetMenu(
	ctx context.Context, req *connect.Request[catalogv1.GetMenuRequest],
) (*connect.Response[catalogv1.GetMenuResponse], error) {
	id, err := uuid.Parse(req.Msg.GetRestaurantId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, errors.New("invalid restaurant_id"))
	}
	menu, err := h.catalog.Menu(ctx, id)
	if err != nil {
		return nil, connectError(ctx, err)
	}
	resp := &catalogv1.GetMenuResponse{Restaurant: toRestaurant(menu.Restaurant), Items: make([]*catalogv1.MenuItem, 0, len(menu.Items))}
	for _, item := range menu.Items {
		resp.Items = append(resp.Items, &catalogv1.MenuItem{
			Id: item.ID.String(), Name: item.Name, Description: item.Description, PriceCents: item.PriceCents,
		})
	}
	return connect.NewResponse(resp), nil
}

func toRestaurant(restaurant catalog.Restaurant) *catalogv1.Restaurant {
	return &catalogv1.Restaurant{Id: restaurant.ID.String(), Name: restaurant.Name}
}

// connectError maps the service's errors to Connect codes, in one place for the domain (#25). Anything unexpected
// goes to connecterr.Internal, so its text never reaches the client.
func connectError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, catalog.ErrRestaurantNotFound):
		return connect.NewError(connect.CodeNotFound, err)
	default:
		return connecterr.Internal(ctx, err)
	}
}
