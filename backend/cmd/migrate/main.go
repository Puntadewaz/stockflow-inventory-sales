// Command migrate applies database migrations and, on an empty database, loads
// demo data. It exits non-zero on any failure so docker compose stops the stack.
package main

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/order"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/database"
)

//go:embed seed.sql
var seedSQL string

// seedLockKey is distinct from the migration lock key.
const seedLockKey = 727_309_002

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("migrate failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx := context.Background()

	pool, err := database.Open(ctx, dbURL, 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	applied, err := database.Migrate(ctx, pool)
	if err != nil {
		return err
	}
	logger.Info("migrations applied", "count", len(applied), "versions", applied)

	if os.Getenv("SKIP_SEED") == "1" {
		return nil
	}
	return seedIfEmpty(ctx, logger, pool)
}

// seedIfEmpty loads demo products when the catalogue is empty, then places two
// sample orders through the real order service, so seeded stock and movements
// follow the same rules as production data.
func seedIfEmpty(ctx context.Context, logger *slog.Logger, pool *pgxpool.Pool) error {
	seeded, err := loadProductsIfEmpty(ctx, pool)
	if err != nil {
		return err
	}
	if !seeded {
		logger.Info("seed skipped: products already exist")
		return nil
	}

	orders := order.NewService(pool)
	samples := []order.CreateInput{
		{
			Customer: "Toko Berkah Jaya",
			Items:    []order.ItemInput{{SKU: "KOPI-ARB-1KG", Qty: 2}, {SKU: "GULA-PAS-1KG", Qty: 5}},
		},
		{
			Customer: "Warung Sejahtera",
			Items:    []order.ItemInput{{SKU: "MIE-GRG-DUS40", Qty: 3}, {SKU: "MINYAK-2L", Qty: 2}},
		},
	}
	for _, in := range samples {
		o, err := orders.Create(ctx, in)
		if err != nil {
			return fmt.Errorf("create sample order: %w", err)
		}
		logger.Info("sample order created", "order_id", o.ID, "total", o.Total)
	}
	logger.Info("seed complete")
	return nil
}

func loadProductsIfEmpty(ctx context.Context, pool *pgxpool.Pool) (bool, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin seed: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", seedLockKey); err != nil {
		return false, fmt.Errorf("acquire seed lock: %w", err)
	}
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM products").Scan(&count); err != nil {
		return false, fmt.Errorf("count products: %w", err)
	}
	if count > 0 {
		return false, nil
	}
	if _, err := tx.Exec(ctx, seedSQL); err != nil {
		return false, fmt.Errorf("load seed data: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit seed: %w", err)
	}
	return true, nil
}
