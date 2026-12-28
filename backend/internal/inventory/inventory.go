// Package inventory handles manual stock adjustments and movement history.
// Order-driven stock changes live in the order package; both write movements
// through ledger.Record.
package inventory

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/ledger"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/product"
)

const (
	maxAdjustQty  = 1_000_000
	maxNoteLength = 200
)

// Movement is one row of stock history.
type Movement struct {
	ID        int       `json:"id"`
	ProductID int       `json:"product_id"`
	Type      string    `json:"type"`
	Qty       int       `json:"qty"`
	Note      *string   `json:"note"`
	CreatedAt time.Time `json:"created_at"`
}

// AdjustInput is the POST /api/products/{id}/stock body.
type AdjustInput struct {
	Type string `json:"type"`
	Qty  int    `json:"qty"`
	Note string `json:"note"`
}

func (in *AdjustInput) Validate() error {
	in.Note = strings.TrimSpace(in.Note)
	fields := map[string][]string{}
	if in.Type != ledger.TypeIn && in.Type != ledger.TypeOut {
		fields["type"] = []string{"must be 'in' or 'out'"}
	}
	if in.Qty < 1 || in.Qty > maxAdjustQty {
		fields["qty"] = []string{fmt.Sprintf("must be an integer between 1 and %d", maxAdjustQty)}
	}
	if utf8.RuneCountInString(in.Note) > maxNoteLength {
		fields["note"] = []string{fmt.Sprintf("must be at most %d characters", maxNoteLength)}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

type Service struct {
	pool     *pgxpool.Pool
	products *product.Service
}

func NewService(pool *pgxpool.Pool, products *product.Service) *Service {
	return &Service{pool: pool, products: products}
}

// Adjust applies an in/out change atomically with its movement row. An `out`
// that would overdraw is rejected by the guarded UPDATE, and nothing is written.
func (s *Service) Adjust(ctx context.Context, productID int, in AdjustInput) (product.Product, error) {
	if err := in.Validate(); err != nil {
		return product.Product{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return product.Product{}, fmt.Errorf("begin adjust stock: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if in.Type == ledger.TypeIn {
		err = applyIn(ctx, tx, productID, in.Qty)
	} else {
		err = applyOut(ctx, tx, productID, in.Qty)
	}
	if err != nil {
		return product.Product{}, err
	}

	if err := ledger.Record(ctx, tx, productID, in.Type, in.Qty, in.Note); err != nil {
		return product.Product{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return product.Product{}, fmt.Errorf("commit adjust stock: %w", err)
	}
	return s.products.Get(ctx, productID)
}

func applyIn(ctx context.Context, tx pgx.Tx, productID, qty int) error {
	tag, err := tx.Exec(ctx, `UPDATE products SET stock = stock + $2 WHERE id = $1`, productID, qty)
	if err != nil {
		return fmt.Errorf("increment stock for product %d: %w", productID, err)
	}
	if tag.RowsAffected() == 0 {
		return apperr.NotFound("product")
	}
	return nil
}

func applyOut(ctx context.Context, tx pgx.Tx, productID, qty int) error {
	var newStock int
	err := tx.QueryRow(ctx,
		`UPDATE products SET stock = stock - $2
		  WHERE id = $1 AND stock >= $2
		  RETURNING stock`, productID, qty,
	).Scan(&newStock)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("decrement stock for product %d: %w", productID, err)
	}

	// Guard failed: either the product is missing or stock is too low.
	var sku string
	var available int
	err = tx.QueryRow(ctx, `SELECT sku, stock FROM products WHERE id = $1`, productID).Scan(&sku, &available)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("product")
	}
	if err != nil {
		return fmt.Errorf("read stock for product %d: %w", productID, err)
	}
	return apperr.InsufficientStock(sku, available)
}

// MovementsPage is one page of history, newest first.
type MovementsPage struct {
	Items []Movement
	Total int
}

// Movements returns a page of history for a product. The product must exist,
// so a typo in the id returns 404 rather than an empty list.
func (s *Service) Movements(ctx context.Context, productID, page, limit int) (MovementsPage, error) {
	if _, err := s.products.Get(ctx, productID); err != nil {
		return MovementsPage{}, err
	}

	var total int
	if err := s.pool.QueryRow(ctx,
		`SELECT count(*) FROM stock_movements WHERE product_id = $1`, productID,
	).Scan(&total); err != nil {
		return MovementsPage{}, fmt.Errorf("count movements: %w", err)
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, product_id, type, qty, note, created_at
		  FROM stock_movements
		 WHERE product_id = $1
		 ORDER BY created_at DESC, id DESC
		 LIMIT $2 OFFSET $3`,
		productID, limit, (page-1)*limit,
	)
	if err != nil {
		return MovementsPage{}, fmt.Errorf("list movements: %w", err)
	}
	defer rows.Close()

	items := make([]Movement, 0, limit)
	for rows.Next() {
		var m Movement
		if err := rows.Scan(&m.ID, &m.ProductID, &m.Type, &m.Qty, &m.Note, &m.CreatedAt); err != nil {
			return MovementsPage{}, fmt.Errorf("scan movement: %w", err)
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return MovementsPage{}, fmt.Errorf("iterate movements: %w", err)
	}
	return MovementsPage{Items: items, Total: total}, nil
}
