# Catalog domain

What customers can browse and buy: restaurants and their menus. It owns the `catalog` schema in
[Postgres](postgres.md). Code: `internal/catalog/`.

## API

`brigade.catalog.v1.CatalogService`, served by `cataloghttp`. Defined in `proto/brigade/catalog/v1/catalog.proto` and served over gRPC and JSON
([ADR-0008](../adr/0008-api-contract.md)). Both methods only read, so Connect clients may call them with GET.

| Method | Who may call it | Returns |
|---|---|---|
| `ListRestaurants` | Anyone, no login | Every restaurant |
| `GetMenu` | Anyone, no login | The restaurant and the items it sells now; `NOT_FOUND` if there's no such restaurant |

## Service API (`catalog.Service`)

| Method | Used by | Does |
|---|---|---|
| `Restaurants` | `cataloghttp` | Lists every restaurant |
| `Menu` | `cataloghttp` | A restaurant and its available items, or `ErrRestaurantNotFound` |
| `AvailableItems` | [Orders](orders.md) | Of the menu item IDs asked for, the ones this restaurant sells now, with name and price. It leaves out the rest and lets the caller decide what that means. |

## Data

- `restaurants`: ID and name.
- `menu_items`: belongs to one restaurant; name, description, price in cents, and whether it's available now.
