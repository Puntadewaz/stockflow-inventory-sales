package order_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/order"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/testdb"
)

// Regression: the Orders screen showed "Something went wrong" after
// placing an order. These tests call GET /api/orders through the real route
// table and decode the body the way the frontend does (data/page/limit/total),
// including a cancelled order, so a missing route or a shape drift fails here.

type listEnvelope struct {
	Data []struct {
		ID          int     `json:"id"`
		Customer    string  `json:"customer"`
		Status      string  `json:"status"`
		Total       int     `json:"total"`
		ItemCount   int     `json:"item_count"`
		CreatedAt   string  `json:"created_at"`
		CancelledAt *string `json:"cancelled_at"`
	} `json:"data"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

func newOrderMux(t *testing.T) (*http.ServeMux, *order.Service, *pgxpool.Pool) {
	t.Helper()
	pool := testdb.Open(t)
	svc := order.NewService(pool)
	mux := http.NewServeMux()
	order.NewHandler(svc, slog.New(slog.NewTextHandler(io.Discard, nil))).RegisterRoutes(mux)
	return mux, svc, pool
}

func getJSON(t *testing.T, mux http.Handler, target string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	var body map[string]any
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("GET %s: body is not JSON (%v): %q", target, err, rec.Body.String())
		}
	}
	return rec, body
}

func TestListHTTP_ReturnsEnvelopeWithCancelledOrder(t *testing.T) {
	mux, svc, pool := newOrderMux(t)
	ctx := context.Background()

	testdb.InsertProduct(t, pool, "HTTP-A", 1000, 100, true)
	placed, err := svc.Create(ctx, order.CreateInput{Customer: "Toko HTTP", Items: []order.ItemInput{{SKU: "HTTP-A", Qty: 2}}})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	cancelled, err := svc.Create(ctx, order.CreateInput{Customer: "Toko Batal", Items: []order.ItemInput{{SKU: "HTTP-A", Qty: 1}}})
	if err != nil {
		t.Fatalf("create second: %v", err)
	}
	if _, err := svc.Cancel(ctx, cancelled.ID); err != nil {
		t.Fatalf("cancel: %v", err)
	}

	rec, _ := getJSON(t, mux, "/api/orders")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/orders status = %d; want 200. body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("Content-Type = %q; want application/json", ct)
	}

	var env listEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Total != 2 || env.Page != 1 || env.Limit != 20 || len(env.Data) != 2 {
		t.Fatalf("envelope = total:%d page:%d limit:%d items:%d; want 2/1/20/2",
			env.Total, env.Page, env.Limit, len(env.Data))
	}
	if env.Data[0].ID != cancelled.ID || env.Data[1].ID != placed.ID {
		t.Fatalf("order = [%d %d]; want newest first [%d %d]",
			env.Data[0].ID, env.Data[1].ID, cancelled.ID, placed.ID)
	}

	gotCancelled := env.Data[0]
	if gotCancelled.Status != order.StatusCancelled || gotCancelled.CancelledAt == nil {
		t.Errorf("cancelled row: status=%q cancelled_at=%v; want CANCELLED with a timestamp",
			gotCancelled.Status, gotCancelled.CancelledAt)
	}
	if gotCancelled.ItemCount != 1 {
		t.Errorf("cancelled row item_count = %d; want 1", gotCancelled.ItemCount)
	}
	gotPlaced := env.Data[1]
	if gotPlaced.Status != order.StatusCreated || gotPlaced.CancelledAt != nil {
		t.Errorf("placed row: status=%q cancelled_at=%v; want CREATED and null", gotPlaced.Status, gotPlaced.CancelledAt)
	}
}

func TestListHTTP_StatusFilterAndValidationEnvelope(t *testing.T) {
	mux, svc, pool := newOrderMux(t)
	ctx := context.Background()

	testdb.InsertProduct(t, pool, "HTTP-B", 500, 10, true)
	if _, err := svc.Create(ctx, order.CreateInput{Customer: "Toko", Items: []order.ItemInput{{SKU: "HTTP-B", Qty: 1}}}); err != nil {
		t.Fatalf("create: %v", err)
	}

	rec, body := getJSON(t, mux, "/api/orders?status=CANCELLED")
	if rec.Code != http.StatusOK {
		t.Fatalf("status filter: status = %d; want 200", rec.Code)
	}
	if total, _ := body["total"].(float64); total != 0 {
		t.Fatalf("status=CANCELLED total = %v; want 0", total)
	}

	rec, body = getJSON(t, mux, "/api/orders?status=DONE&page=0")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("bad query: status = %d; want 400", rec.Code)
	}
	errObj, ok := body["error"].(map[string]any)
	if !ok {
		t.Fatalf("bad query: missing error object in %v", body)
	}
	if errObj["code"] != "VALIDATION_FAILED" {
		t.Fatalf("bad query: code = %v; want VALIDATION_FAILED", errObj["code"])
	}
	fields, _ := errObj["fields"].(map[string]any)
	if _, ok := fields["status"]; !ok {
		t.Errorf("bad query: fields = %v; want a status entry", fields)
	}
	if _, ok := fields["page"]; !ok {
		t.Errorf("bad query: fields = %v; want a page entry", fields)
	}
}
