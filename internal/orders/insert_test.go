package orders

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Jpendy/brigade/internal/testdb"
)

// TestInsertRollsBack makes the second line fail after the order row is written, and checks
// that nothing was saved. Internal test: it calls insert directly to force the mid-transaction failure.
func TestInsertRollsBack(t *testing.T) {
	pool := testdb.Start(t)
	testdb.Seed(t, pool)
	service := New(pool, nil) // insert doesn't read the menu

	_, err := service.insert(context.Background(), Order{
		CustomerID:    uuid.MustParse("0193f000-0000-7000-8000-000000000001"),
		RestaurantID:  uuid.MustParse("01938a10-0000-7000-8000-000000000001"),
		SubtotalCents: 1600,
		Items: []Line{
			{MenuItemID: uuid.MustParse("01938a10-0000-7000-8000-000000000101"), Name: "Classic Burger", UnitPriceCents: 1150, Quantity: 1},
			// No such menu item: the foreign key fails, as it would if the item were deleted mid-request.
			{MenuItemID: uuid.MustParse("0193f000-0000-7000-8000-00000000dead"), Name: "Ghost", UnitPriceCents: 450, Quantity: 1},
		},
	})
	if err == nil {
		t.Fatal("insert succeeded, want a foreign key error")
	}

	var orders, lines int
	if err := pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM orders.orders), (SELECT count(*) FROM orders.order_items)`).Scan(&orders, &lines); err != nil {
		t.Fatal(err)
	}
	if orders != 0 || lines != 0 {
		t.Errorf("after rollback: %d orders, %d lines; want 0 and 0", orders, lines)
	}
}
