package product_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/testdb"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/product"
)

func requireStatus(t *testing.T, err error, status int, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Status != status || ae.Code != code {
		t.Fatalf("expected %d %s, got %v", status, code, err)
	}
}

// PUT must not change stock or sku, and it changes only the mutable fields.
func TestUpdate_DoesNotTouchStockOrSKU(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	id := testdb.InsertProduct(t, pool, "PUT-SKU", 1000, 7, true)

	active := false
	p, err := svc.Update(context.Background(), id, product.UpdateInput{Name: "Baru", Price: intp(2500), IsActive: &active})
	if err != nil {
		t.Fatalf("update: %v", err)
	}
	if p.Name != "Baru" || p.Price != 2500 || p.IsActive {
		t.Errorf("mutable fields not updated: %+v", p)
	}
	if p.SKU != "PUT-SKU" || p.Stock != 7 {
		t.Errorf("sku/stock changed: sku=%s stock=%d", p.SKU, p.Stock)
	}
}

func TestUpdate_MissingIsNotFound(t *testing.T) {
	pool := testdb.Open(t)
	_, err := product.NewService(pool).Update(context.Background(), 999, product.UpdateInput{Name: "x", Price: intp(1)})
	requireStatus(t, err, 404, "NOT_FOUND")
}

// A product with movements (history) can never be deleted.
func TestDelete_ProductWithHistoryIsConflict(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	id := testdb.InsertProduct(t, pool, "HIST", 1000, 0, true)
	if _, err := pool.Exec(context.Background(),
		`INSERT INTO stock_movements (product_id, type, qty) VALUES ($1, 'in', 1)`, id); err != nil {
		t.Fatalf("seed movement: %v", err)
	}

	requireStatus(t, svc.Delete(context.Background(), id), 409, "PRODUCT_HAS_HISTORY")
	if n := testdb.Count(t, pool, `SELECT count(*) FROM products WHERE id = $1`, id); n != 1 {
		t.Errorf("product with history was deleted")
	}
}

func TestDelete_ProductWithoutHistoryIsRemoved(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	id := testdb.InsertProduct(t, pool, "FRESH", 1000, 0, true)
	if err := svc.Delete(context.Background(), id); err != nil {
		t.Fatalf("delete: %v", err)
	}
	requireStatus(t, svc.Delete(context.Background(), id), 404, "NOT_FOUND")
}

// Initial stock on create is recorded as an `in` movement in the same transaction.
func TestCreate_InitialStockIsRecorded(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	p, err := svc.Create(context.Background(), product.CreateInput{
		SKU: "NEW-1", Name: "Baru", Price: intp(500), Stock: 4, IsActive: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if p.LastMovementAt == nil {
		t.Errorf("last_movement_at should be set after initial stock")
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements WHERE product_id = $1 AND type = 'in'`, p.ID); n != 1 {
		t.Errorf("initial movements = %d; want 1", n)
	}
}

func TestCreate_DuplicateSKUIsValidationError(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	in := product.CreateInput{SKU: "DUP", Name: "A", Price: intp(1), IsActive: true}
	if _, err := svc.Create(context.Background(), in); err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err := svc.Create(context.Background(), in)
	requireStatus(t, err, 400, "VALIDATION_FAILED")
}

func TestSummary_IsServerComputed(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	testdb.InsertProduct(t, pool, "S-1", 100, 10, true) // low stock (<= 10), value 1000
	testdb.InsertProduct(t, pool, "S-2", 200, 50, true) // value 10000
	testdb.InsertProduct(t, pool, "S-3", 300, 2, false) // inactive, low stock, value 600

	sum, err := svc.Summary(context.Background())
	if err != nil {
		t.Fatalf("summary: %v", err)
	}
	if sum.TotalProducts != 3 || sum.ActiveProducts != 2 || sum.LowStockCount != 2 {
		t.Errorf("counts = %+v", sum)
	}
	if sum.TotalStockValue != 11600 {
		t.Errorf("total stock value = %d; want 11600", sum.TotalStockValue)
	}
}

func TestList_SearchStatusAndPaging(t *testing.T) {
	pool := testdb.Open(t)
	svc := product.NewService(pool)
	testdb.InsertProduct(t, pool, "KOPI-1", 100, 10, true)
	testdb.InsertProduct(t, pool, "KOPI-2", 100, 10, false)
	testdb.InsertProduct(t, pool, "TEH-1", 100, 10, true)
	testdb.InsertProduct(t, pool, "100%_X", 100, 10, true) // LIKE wildcards must be literal

	q := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	params, err := product.ParseListParams(q(map[string]string{"search": "kopi", "status": "active"}))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	res, err := svc.List(context.Background(), params)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if res.Total != 1 || len(res.Items) != 1 || res.Items[0].SKU != "KOPI-1" {
		t.Errorf("search+active = %+v", res)
	}

	params, _ = product.ParseListParams(q(map[string]string{"search": "%"}))
	res, _ = svc.List(context.Background(), params)
	if res.Total != 1 || res.Items[0].SKU != "100%_X" {
		t.Errorf("'%%' must match literally, got total=%d", res.Total)
	}

	params, _ = product.ParseListParams(q(map[string]string{"limit": "2", "page": "2"}))
	res, _ = svc.List(context.Background(), params)
	if res.Total != 4 || len(res.Items) != 2 {
		t.Errorf("paging: total=%d items=%d", res.Total, len(res.Items))
	}
}

func TestParseListParams_Rejects(t *testing.T) {
	bad := []map[string]string{
		{"status": "nope"},
		{"sort": "drop table"},
		{"order": "sideways"},
		{"limit": "101"},
		{"page": "0"},
	}
	for _, m := range bad {
		_, err := product.ParseListParams(func(k string) string { return m[k] })
		requireStatus(t, err, 400, "VALIDATION_FAILED")
	}
}

func intp(v int) *int { return &v }
