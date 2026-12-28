// Package product owns the product catalogue: CRUD, search/filter/pagination,
// and server-computed summary figures.
package product

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/ledger"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/platform/database"
)

// LowStockThreshold: a product is "low stock" when stock <= this value.
const LowStockThreshold = 10

type Product struct {
	ID             int        `json:"id"`
	SKU            string     `json:"sku"`
	Name           string     `json:"name"`
	Price          int        `json:"price"`
	Stock          int        `json:"stock"`
	IsActive       bool       `json:"is_active"`
	LastMovementAt *time.Time `json:"last_movement_at"`
	CreatedAt      time.Time  `json:"created_at"`
}

// Summary is derived on the server so the UI never sums data it only sees a page of.
type Summary struct {
	TotalProducts   int   `json:"total_products"`
	ActiveProducts  int   `json:"active_products"`
	TotalStockValue int64 `json:"total_stock_value"`
	LowStockCount   int   `json:"low_stock_count"`
	LowStockLimit   int   `json:"low_stock_limit"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Get returns one product or apperr.NotFound.
func (s *Service) Get(ctx context.Context, id int) (Product, error) {
	return getProduct(ctx, s.pool, id)
}

// Create inserts a product. Initial stock is recorded as an `in` movement in
// the same transaction, so every unit of stock has a history entry.
func (s *Service) Create(ctx context.Context, in CreateInput) (Product, error) {
	if err := in.Validate(); err != nil {
		return Product{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Product{}, fmt.Errorf("begin create product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var id int
	err = tx.QueryRow(ctx,
		`INSERT INTO products (sku, name, price, stock, is_active)
		 VALUES ($1, $2, $3, $4, $5) RETURNING id`,
		in.SKU, in.Name, *in.Price, in.Stock, in.IsActive,
	).Scan(&id)
	if err != nil {
		if isUniqueViolation(err) {
			return Product{}, apperr.Validation(map[string][]string{"sku": {"sku already exists"}})
		}
		return Product{}, fmt.Errorf("insert product: %w", err)
	}
	if in.Stock > 0 {
		if err := ledger.Record(ctx, tx, id, ledger.TypeIn, in.Stock, "initial stock"); err != nil {
			return Product{}, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return Product{}, fmt.Errorf("commit create product: %w", err)
	}
	return getProduct(ctx, s.pool, id)
}

// Update changes name, price and active flag. SKU and stock are immutable here:
// stock changes only through movements, and SKU is referenced by order items.
func (s *Service) Update(ctx context.Context, id int, in UpdateInput) (Product, error) {
	if err := in.Validate(); err != nil {
		return Product{}, err
	}
	tag, err := s.pool.Exec(ctx,
		`UPDATE products
		    SET name = $2, price = $3, is_active = COALESCE($4, is_active)
		  WHERE id = $1`,
		id, in.Name, *in.Price, in.IsActive,
	)
	if err != nil {
		return Product{}, fmt.Errorf("update product %d: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return Product{}, apperr.NotFound("product")
	}
	return getProduct(ctx, s.pool, id)
}

// Delete removes a product only when it has no movement history. History is
// never deleted: the check runs under a row lock, and the foreign key from
// sales_order_items backs it up if an order references the SKU.
func (s *Service) Delete(ctx context.Context, id int) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin delete product: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var locked int
	err = tx.QueryRow(ctx, `SELECT id FROM products WHERE id = $1 FOR UPDATE`, id).Scan(&locked)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("product")
	}
	if err != nil {
		return fmt.Errorf("lock product %d: %w", id, err)
	}

	var hasHistory bool
	if err := tx.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM stock_movements WHERE product_id = $1)`, id,
	).Scan(&hasHistory); err != nil {
		return fmt.Errorf("check product history: %w", err)
	}
	if hasHistory {
		return productHasHistory()
	}

	if _, err := tx.Exec(ctx, `DELETE FROM products WHERE id = $1`, id); err != nil {
		if isForeignKeyViolation(err) {
			return productHasHistory()
		}
		return fmt.Errorf("delete product %d: %w", id, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit delete product: %w", err)
	}
	return nil
}

func productHasHistory() error {
	return apperr.Conflict("PRODUCT_HAS_HISTORY", "product has stock movement history and cannot be deleted")
}

// Summary returns catalogue totals in one query.
func (s *Service) Summary(ctx context.Context) (Summary, error) {
	var sum Summary
	err := s.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE is_active),
		       COALESCE(SUM(price::bigint * stock), 0),
		       count(*) FILTER (WHERE stock <= $1)
		  FROM products`, LowStockThreshold,
	).Scan(&sum.TotalProducts, &sum.ActiveProducts, &sum.TotalStockValue, &sum.LowStockCount)
	if err != nil {
		return Summary{}, fmt.Errorf("summary query: %w", err)
	}
	sum.LowStockLimit = LowStockThreshold
	return sum, nil
}

// escapeLike makes user input literal inside an ILIKE pattern.
func escapeLike(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

// isUniqueViolation / isForeignKeyViolation check PostgreSQL SQLSTATE codes.
func isUniqueViolation(err error) bool { return sqlState(err) == "23505" }

func isForeignKeyViolation(err error) bool { return sqlState(err) == "23503" }

func sqlState(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}

func getProduct(ctx context.Context, q database.DBTX, id int) (Product, error) {
	var p Product
	err := q.QueryRow(ctx, `
		SELECT p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at,
		       lm.last_movement_at
		  FROM products p
		  LEFT JOIN LATERAL (
		        SELECT max(m.created_at) AS last_movement_at
		          FROM stock_movements m
		         WHERE m.product_id = p.id
		  ) lm ON true
		 WHERE p.id = $1`, id,
	).Scan(&p.ID, &p.SKU, &p.Name, &p.Price, &p.Stock, &p.IsActive, &p.CreatedAt, &p.LastMovementAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Product{}, apperr.NotFound("product")
	}
	if err != nil {
		return Product{}, fmt.Errorf("get product %d: %w", id, err)
	}
	return p, nil
}
