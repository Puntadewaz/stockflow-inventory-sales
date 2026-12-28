package inventory_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/inventory"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/testdb"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/product"
)

func TestAdjust_OutOverdrawWritesNothing(t *testing.T) {
	pool := testdb.Open(t)
	products := product.NewService(pool)
	inv := inventory.NewService(pool, products)
	id := testdb.InsertProduct(t, pool, "SKU-OUT", 1000, 3, true)

	_, err := inv.Adjust(context.Background(), id, inventory.AdjustInput{Type: "out", Qty: 4, Note: "shrinkage"})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != "INSUFFICIENT_STOCK" || ae.Status != 409 {
		t.Fatalf("expected 409 INSUFFICIENT_STOCK, got %v", err)
	}
	if ae.Extra["available"] != 3 || ae.Extra["sku"] != "SKU-OUT" {
		t.Errorf("unexpected extras: %v", ae.Extra)
	}
	if got := testdb.Stock(t, pool, id); got != 3 {
		t.Errorf("stock = %d; want 3", got)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements`); n != 0 {
		t.Errorf("movements = %d; want 0", n)
	}
}

func TestAdjust_InAndOutWriteMovementAtomically(t *testing.T) {
	pool := testdb.Open(t)
	inv := inventory.NewService(pool, product.NewService(pool))
	id := testdb.InsertProduct(t, pool, "SKU-ADJ", 1000, 3, true)

	if _, err := inv.Adjust(context.Background(), id, inventory.AdjustInput{Type: "in", Qty: 7, Note: " restock "}); err != nil {
		t.Fatalf("in: %v", err)
	}
	p, err := inv.Adjust(context.Background(), id, inventory.AdjustInput{Type: "out", Qty: 2})
	if err != nil {
		t.Fatalf("out: %v", err)
	}
	if p.Stock != 8 {
		t.Errorf("stock = %d; want 8", p.Stock)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements WHERE product_id = $1`, id); n != 2 {
		t.Errorf("movements = %d; want 2", n)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements WHERE note = 'restock'`); n != 1 {
		t.Errorf("trimmed note not stored")
	}
}

func TestAdjust_UnknownProductIsNotFound(t *testing.T) {
	pool := testdb.Open(t)
	inv := inventory.NewService(pool, product.NewService(pool))
	_, err := inv.Adjust(context.Background(), 424242, inventory.AdjustInput{Type: "in", Qty: 1})
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != 404 {
		t.Fatalf("expected 404, got %v", err)
	}
}
