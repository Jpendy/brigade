# People

The three kinds of user. Brigade is a marketplace: it serves all three, and money flows between them.

## Customer

Browses restaurants and their menus, and places orders. Today the customer is the only user with endpoints: see
[Catalog](catalog.md#api) and [Orders](orders.md#api). Anyone who signs up in
[Keycloak](keycloak.md) is a customer. Until #84 puts the API behind that login, a request names its customer ID itself.

## Restaurant

Sells food through Brigade. Restaurants and their menus exist as data in the [catalog](catalog.md), loaded from
seed data for now; managing a menu and accepting orders come in later phases.

## Courier

Picks up and delivers orders. Couriers arrive with dispatch (matching a courier to an order by location), planned
as an outpost service in the [roadmap](../roadmap.md).
