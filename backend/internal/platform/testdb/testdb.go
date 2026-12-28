// Package testdb provides a real PostgreSQL database for integration tests.
// Tests are skipped unless TEST_DATABASE_URL is set, so `go test ./...` stays
// usable without a database. The helper truncates tables, so it refuses any
// database whose name does not contain "test" to protect development data.
package testdb

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/database"
)

// Open returns a migrated pool with all tables emptied. It skips the test when
// TEST_DATABASE_URL is unset.
func Open(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping integration test")
	}
	ctx := context.Background()

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse TEST_DATABASE_URL: invalid URL")
	}
	if !strings.Contains(strings.ToLower(cfg.ConnConfig.Database), "test") {
		t.Fatalf("refusing to truncate database %q: name must contain \"test\"", cfg.ConnConfig.Database)
	}

	pool, err := database.Open(ctx, url, 20)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	if _, err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	if _, err := pool.Exec(ctx,
		`TRUNCATE sales_order_items, sales_orders, stock_movements, products RESTART IDENTITY CASCADE`); err != nil {
		t.Fatalf("truncate test tables: %v", err)
	}
	return pool
}

// InsertProduct creates a product directly, bypassing services, so tests set up
// exact stock and status values.
func InsertProduct(t testing.TB, pool *pgxpool.Pool, sku string, price, stock int, active bool) int {
	t.Helper()
	var id int
	err := pool.QueryRow(context.Background(),
		`INSERT INTO products (sku, name, price, stock, is_active) VALUES ($1, $1, $2, $3, $4) RETURNING id`,
		sku, price, stock, active,
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert product %s: %v", sku, err)
	}
	return id
}

// Count runs a COUNT(*)-style query that returns one integer.
func Count(t testing.TB, pool *pgxpool.Pool, query string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatalf("count query failed: %v", err)
	}
	return n
}

// Stock reads the current stock of a product.
func Stock(t testing.TB, pool *pgxpool.Pool, id int) int {
	t.Helper()
	return Count(t, pool, `SELECT stock FROM products WHERE id = $1`, id)
}
