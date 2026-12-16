# Catalog domain

What customers can browse and buy: restaurants and their menus. It owns the `catalog` schema in
[Postgres](postgres.md). Code: `internal/catalog/`.

## HTTP API (`cataloghttp`)

| Route | Returns |
|---|---|
| `GET /restaurants` | Every restaurant |
| `GET /restaurants/{id}/menu` | The restaurant and the items it sells now; 404 if there's no such restaurant |

## Service API (`catalog.Service`)

| Method | Used by | Does |
|---|---|---|
| `Restaurants` | `cataloghttp` | Lists every restaurant |
| `Menu` | `cataloghttp` | A restaurant and its available items, or `ErrRestaurantNotFound` |
| `AvailableItems` | [Orders](orders.md) | Of the menu item IDs asked for, the ones this restaurant sells now, with name and price. It leaves out the rest and lets the caller decide what that means. |

## Data

- `restaurants`: ID and name.
- `menu_items`: belongs to one restaurant; name, description, price in cents, and whether it's available now.
