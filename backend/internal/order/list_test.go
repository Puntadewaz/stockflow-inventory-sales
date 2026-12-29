package order_test

import (
	"context"
	"net/url"
	"testing"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/order"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/testdb"
)

func queryGetter(raw string) func(string) string {
	v, _ := url.ParseQuery(raw)
	return func(k string) string { return v.Get(k) }
}

func TestParseListParams_Defaults(t *testing.T) {
	p, err := order.ParseListParams(queryGetter(""))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Status != "" || p.Page != 1 || p.Limit != 20 {
		t.Fatalf("defaults = %+v; want all statuses, page 1, limit 20", p)
	}
}

func TestParseListParams_RejectsBadValues(t *testing.T) {
	cases := map[string]string{
		"status=DONE":    "status",
		"status=created": "status",
		"page=0":         "page",
		"page=abc":       "page",
		"limit=0":        "limit",
		"limit=101":      "limit",
	}
	for raw, field := range cases {
		_, err := order.ParseListParams(queryGetter(raw))
		ae := requireAppErr(t, err, 400, "VALIDATION_FAILED")
		if _, ok := ae.Fields[field]; !ok {
			t.Errorf("%s: expected field error on %q, got %v", raw, field, ae.Fields)
		}
	}
}

// The Orders list is newest first, shows the item count for each order,
// and filters by status without changing stored data.
func TestList_NewestFirstWithItemCountAndStatusFilter(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)
	ctx := context.Background()

	testdb.InsertProduct(t, pool, "LST-A", 1000, 100, true)
	testdb.InsertProduct(t, pool, "LST-B", 2000, 100, true)

	first, err := svc.Create(ctx, order.CreateInput{Customer: "Toko 1", Items: []order.ItemInput{
		{SKU: "LST-A", Qty: 1}, {SKU: "LST-B", Qty: 1},
	}})
	if err != nil {
		t.Fatalf("create first: %v", err)
	}
	second, err := svc.Create(ctx, order.CreateInput{Customer: "Toko 2", Items: []order.ItemInput{
		{SKU: "LST-A", Qty: 2},
	}})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := svc.Cancel(ctx, first.ID); err != nil {
		t.Fatalf("cancel first: %v", err)
	}

	all, err := svc.List(ctx, order.ListParams{Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("list all: %v", err)
	}
	if all.Total != 2 || len(all.Items) != 2 {
		t.Fatalf("all: total=%d items=%d; want 2 and 2", all.Total, len(all.Items))
	}
	if all.Items[0].ID != second.ID || all.Items[1].ID != first.ID {
		t.Fatalf("order = [%d %d]; want newest first [%d %d]",
			all.Items[0].ID, all.Items[1].ID, second.ID, first.ID)
	}
	if all.Items[1].ItemCount != 2 || all.Items[0].ItemCount != 1 {
		t.Errorf("item_count = [%d %d]; want [1 2] for [second first]",
			all.Items[0].ItemCount, all.Items[1].ItemCount)
	}
	if all.Items[1].Status != order.StatusCancelled || all.Items[1].CancelledAt == nil {
		t.Errorf("cancelled order: status=%q cancelled_at=%v", all.Items[1].Status, all.Items[1].CancelledAt)
	}

	cancelled, err := svc.List(ctx, order.ListParams{Status: order.StatusCancelled, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("list cancelled: %v", err)
	}
	if cancelled.Total != 1 || len(cancelled.Items) != 1 || cancelled.Items[0].ID != first.ID {
		t.Fatalf("cancelled filter: total=%d items=%+v", cancelled.Total, cancelled.Items)
	}

	created, err := svc.List(ctx, order.ListParams{Status: order.StatusCreated, Page: 1, Limit: 20})
	if err != nil {
		t.Fatalf("list created: %v", err)
	}
	if created.Total != 1 || created.Items[0].ID != second.ID {
		t.Fatalf("created filter: total=%d items=%+v", created.Total, created.Items)
	}
}

func TestList_PaginationTotalMatchesPages(t *testing.T) {
	pool := testdb.Open(t)
	svc := order.NewService(pool)
	ctx := context.Background()
	testdb.InsertProduct(t, pool, "PAG-A", 1000, 100, true)

	for i := 0; i < 3; i++ {
		if _, err := svc.Create(ctx, order.CreateInput{Customer: "Toko", Items: []order.ItemInput{{SKU: "PAG-A", Qty: 1}}}); err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}

	page2, err := svc.List(ctx, order.ListParams{Page: 2, Limit: 2})
	if err != nil {
		t.Fatalf("list page 2: %v", err)
	}
	if page2.Total != 3 || len(page2.Items) != 1 {
		t.Fatalf("page 2: total=%d items=%d; want 3 and 1", page2.Total, len(page2.Items))
	}

	beyond, err := svc.List(ctx, order.ListParams{Page: 5, Limit: 2})
	if err != nil {
		t.Fatalf("list beyond last page: %v", err)
	}
	if beyond.Total != 3 || len(beyond.Items) != 0 {
		t.Fatalf("beyond: total=%d items=%d; want 3 and 0", beyond.Total, len(beyond.Items))
	}
}
