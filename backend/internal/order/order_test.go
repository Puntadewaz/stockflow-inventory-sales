package order_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/order"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/testdb"
)

// Integration tests run against real PostgreSQL (see testdb). They are the
// proof for the data-safety requirements, not mocks.

func requireAppErr(t *testing.T, err error, status int, code string) *apperr.Error {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) {
		t.Fatalf("expected *apperr.Error, got %T: %v", err, err)
	}
	if ae.Status != status || ae.Code != code {
		t.Fatalf("expected %d %s, got %d %s (%v)", status, code, ae.Status, ae.Code, ae.Message)
	}
	return ae
}

// Requirement: when any item is insufficient, nothing may be written.
func TestCreateOrder_InsufficientStockWritesNothing(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)

	// Two items. "AAA" is sorted first and can be satisfied; "BBB" cannot.
	// A naive implementation would decrement AAA before failing on BBB.
	aaa := testdb.InsertProduct(t, pool, "AAA", 1000, 10, true)
	bbb := testdb.InsertProduct(t, pool, "BBB", 2000, 1, true)

	_, err := svc.Create(context.Background(), order.CreateInput{
		Customer: "Toko Uji",
		Items: []order.ItemInput{
			{SKU: "BBB", Qty: 5},
			{SKU: "AAA", Qty: 2},
		},
	})
	ae := requireAppErr(t, err, 409, "INSUFFICIENT_STOCK")
	if ae.Extra["sku"] != "BBB" || ae.Extra["available"] != 1 {
		t.Fatalf("expected sku BBB with available 1, got %v", ae.Extra)
	}

	if got := testdb.Stock(t, pool, aaa); got != 10 {
		t.Errorf("AAA stock changed to %d; must stay 10", got)
	}
	if got := testdb.Stock(t, pool, bbb); got != 1 {
		t.Errorf("BBB stock changed to %d; must stay 1", got)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM sales_orders`); n != 0 {
		t.Errorf("sales_orders rows = %d; want 0", n)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM sales_order_items`); n != 0 {
		t.Errorf("sales_order_items rows = %d; want 0", n)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements`); n != 0 {
		t.Errorf("stock_movements rows = %d; want 0", n)
	}
}

// Requirement: the happy path decrements stock, writes movements, and computes
// the total on the server from the product prices.
func TestCreateOrder_HappyPath(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)

	kopi := testdb.InsertProduct(t, pool, "KOPI", 185000, 10, true)
	gula := testdb.InsertProduct(t, pool, "GULA", 16500, 10, true)

	o, err := svc.Create(context.Background(), order.CreateInput{
		Customer: "  Toko Uji  ",
		Items: []order.ItemInput{
			{SKU: "KOPI", Qty: 2},
			{SKU: "GULA", Qty: 5},
		},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}

	if o.Customer != "Toko Uji" {
		t.Errorf("customer = %q; want trimmed %q", o.Customer, "Toko Uji")
	}
	if o.Status != order.StatusCreated {
		t.Errorf("status = %q; want CREATED", o.Status)
	}
	wantTotal := 185000*2 + 16500*5
	if o.Total != wantTotal {
		t.Errorf("total = %d; want %d", o.Total, wantTotal)
	}
	if len(o.Items) != 2 || o.Items[0].SKU != "GULA" || o.Items[1].SKU != "KOPI" {
		t.Errorf("items not returned in sku order: %+v", o.Items)
	}

	if got := testdb.Stock(t, pool, kopi); got != 8 {
		t.Errorf("KOPI stock = %d; want 8", got)
	}
	if got := testdb.Stock(t, pool, gula); got != 5 {
		t.Errorf("GULA stock = %d; want 5", got)
	}
	if n := testdb.Count(t, pool,
		`SELECT count(*) FROM stock_movements WHERE type = 'out' AND note = $1`,
		fmt.Sprintf("order #%d", o.ID)); n != 2 {
		t.Errorf("out movements for order = %d; want 2", n)
	}
}

// Requirement: validation failures happen before any write.
func TestCreateOrder_ValidationRejectsWithoutWriting(t *testing.T) {
	cases := []struct {
		name  string
		input order.CreateInput
		field string
	}{
		{"empty items", order.CreateInput{Customer: "X"}, "items"},
		{"zero qty", order.CreateInput{Customer: "X", Items: []order.ItemInput{{SKU: "AAA", Qty: 0}}}, "items[0].qty"},
		{"duplicate sku", order.CreateInput{Customer: "X", Items: []order.ItemInput{{SKU: "AAA", Qty: 1}, {SKU: "AAA", Qty: 1}}}, "items[1].sku"},
		{"unknown sku", order.CreateInput{Customer: "X", Items: []order.ItemInput{{SKU: "AAA", Qty: 1}, {SKU: "NOPE", Qty: 1}}}, "items[1].sku"},
		{"inactive product", order.CreateInput{Customer: "X", Items: []order.ItemInput{{SKU: "OFF", Qty: 1}}}, "items[0].sku"},
		{"missing customer", order.CreateInput{Items: []order.ItemInput{{SKU: "AAA", Qty: 1}}}, "customer"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pool := testdb.Open(t)
			svc := order.NewService(pool)
			aaa := testdb.InsertProduct(t, pool, "AAA", 1000, 10, true)
			testdb.InsertProduct(t, pool, "OFF", 1000, 10, false)

			_, err := svc.Create(context.Background(), tc.input)
			ae := requireAppErr(t, err, 400, "VALIDATION_FAILED")
			if _, ok := ae.Fields[tc.field]; !ok {
				t.Errorf("expected field error on %q, got %v", tc.field, ae.Fields)
			}
			if got := testdb.Stock(t, pool, aaa); got != 10 {
				t.Errorf("AAA stock = %d; must stay 10", got)
			}
			if n := testdb.Count(t, pool, `SELECT count(*) FROM sales_orders`); n != 0 {
				t.Errorf("sales_orders rows = %d; want 0", n)
			}
		})
	}
}

// Requirement: 20 concurrent orders for 5 units yield exactly 5 successes,
// 15 INSUFFICIENT_STOCK responses, and a final stock of 0 (never negative).
// Run with `go test -race` against a real database.
func TestCreateOrder_ConcurrentOversellNeverGoesNegative(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)
	id := testdb.InsertProduct(t, pool, "HOT", 1000, 5, true)

	const workers = 20
	var (
		wg         sync.WaitGroup
		successes  atomic.Int64
		conflicts  atomic.Int64
		unexpected sync.Map
	)
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			_, err := svc.Create(context.Background(), order.CreateInput{
				Customer: fmt.Sprintf("Pembeli %d", i),
				Items:    []order.ItemInput{{SKU: "HOT", Qty: 1}},
			})
			var ae *apperr.Error
			switch {
			case err == nil:
				successes.Add(1)
			case errors.As(err, &ae) && ae.Code == "INSUFFICIENT_STOCK" && ae.Status == 409:
				conflicts.Add(1)
			default:
				unexpected.Store(i, err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	unexpected.Range(func(k, v any) bool {
		t.Errorf("worker %v: unexpected error: %v", k, v)
		return true
	})
	if successes.Load() != 5 {
		t.Errorf("successes = %d; want 5", successes.Load())
	}
	if conflicts.Load() != 15 {
		t.Errorf("conflicts = %d; want 15", conflicts.Load())
	}
	if got := testdb.Stock(t, pool, id); got != 0 {
		t.Errorf("final stock = %d; want 0", got)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'out'`); n != 5 {
		t.Errorf("out movements = %d; want 5", n)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM sales_orders`); n != 5 {
		t.Errorf("orders = %d; want 5", n)
	}
}

// Requirement: cancel restores stock with `in` movements; a second cancel is 409;
// an unknown order is 404.
func TestCancelOrder(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)
	id := testdb.InsertProduct(t, pool, "CNC", 1000, 10, true)

	o, err := svc.Create(context.Background(), order.CreateInput{
		Customer: "Toko Uji",
		Items:    []order.ItemInput{{SKU: "CNC", Qty: 4}},
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if got := testdb.Stock(t, pool, id); got != 6 {
		t.Fatalf("stock after order = %d; want 6", got)
	}

	cancelled, err := svc.Cancel(context.Background(), o.ID)
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancelled.Status != order.StatusCancelled || cancelled.CancelledAt == nil {
		t.Errorf("order not marked cancelled: %+v", cancelled)
	}
	if got := testdb.Stock(t, pool, id); got != 10 {
		t.Errorf("stock after cancel = %d; want 10", got)
	}
	if n := testdb.Count(t, pool, `SELECT count(*) FROM stock_movements WHERE type = 'in' AND note = $1`,
		fmt.Sprintf("cancel order #%d", o.ID)); n != 1 {
		t.Errorf("cancel 'in' movements = %d; want 1", n)
	}

	_, err = svc.Cancel(context.Background(), o.ID)
	requireAppErr(t, err, 409, "ORDER_ALREADY_CANCELLED")
	if got := testdb.Stock(t, pool, id); got != 10 {
		t.Errorf("double cancel changed stock to %d; must stay 10", got)
	}

	_, err = svc.Cancel(context.Background(), 999999)
	requireAppErr(t, err, 404, "NOT_FOUND")
}
