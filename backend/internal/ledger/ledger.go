// Package ledger writes stock movement rows. Every stock change must call
// Record inside the same transaction as the UPDATE to products.stock, so the
// movement history can never disagree with the current stock.
package ledger

import (
	"context"
	"fmt"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/database"
)

const (
	TypeIn  = "in"
	TypeOut = "out"
)

// Record inserts one movement. The caller guarantees qty > 0 and that it runs
// in the same transaction as the matching stock update.
func Record(ctx context.Context, q database.DBTX, productID int, movementType string, qty int, note string) error {
	_, err := q.Exec(ctx,
		`INSERT INTO stock_movements (product_id, type, qty, note) VALUES ($1, $2, $3, NULLIF($4, ''))`,
		productID, movementType, qty, note,
	)
	if err != nil {
		return fmt.Errorf("record stock movement for product %d: %w", productID, err)
	}
	return nil
}
