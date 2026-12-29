// Package order implements sales orders. Creating an order is the critical
// path of the system: stock must never go negative, and an order can't exist
// without its stock movements (or the other way around). See Service.Create.
package order

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/ledger"
)

const (
	maxItemsPerOrder = 50
	maxItemQty       = 10_000
	maxCustomerLen   = 120
	maxSKULen        = 64
)

// Statuses stored in sales_orders.status.
const (
	StatusCreated   = "CREATED"
	StatusCancelled = "CANCELLED"
)

type Order struct {
	ID          int        `json:"id"`
	Customer    string     `json:"customer"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	CreatedAt   time.Time  `json:"created_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
	Items       []Item     `json:"items"`
}

// Item is one order line. Prices come from the products table, not the client.
type Item struct {
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Qty       int    `json:"qty"`
	UnitPrice int    `json:"unit_price"`
	LineTotal int    `json:"line_total"`
}

// CreateInput is the POST /api/orders body. The client sends only sku and qty.
type CreateInput struct {
	Customer string      `json:"customer"`
	Items    []ItemInput `json:"items"`
}

type ItemInput struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

// Validate normalises the input and checks everything that can be checked
// without touching the database. Nothing is written when this fails.
func (in *CreateInput) Validate() error {
	in.Customer = strings.TrimSpace(in.Customer)
	fields := map[string][]string{}

	switch n := utf8.RuneCountInString(in.Customer); {
	case n == 0:
		fields["customer"] = []string{"is required"}
	case n > maxCustomerLen:
		fields["customer"] = []string{fmt.Sprintf("must be at most %d characters", maxCustomerLen)}
	}

	switch {
	case len(in.Items) == 0:
		fields["items"] = []string{"must contain at least one item"}
	case len(in.Items) > maxItemsPerOrder:
		fields["items"] = []string{fmt.Sprintf("must contain at most %d items", maxItemsPerOrder)}
	}

	firstIndex := map[string]int{}
	for i := range in.Items {
		it := &in.Items[i]
		it.SKU = strings.TrimSpace(it.SKU)
		skuKey := fmt.Sprintf("items[%d].sku", i)
		qtyKey := fmt.Sprintf("items[%d].qty", i)

		switch {
		case it.SKU == "":
			fields[skuKey] = []string{"is required"}
		case utf8.RuneCountInString(it.SKU) > maxSKULen:
			fields[skuKey] = []string{fmt.Sprintf("must be at most %d characters", maxSKULen)}
		default:
			if first, dup := firstIndex[it.SKU]; dup {
				fields[skuKey] = []string{fmt.Sprintf("duplicate sku %q (same as items[%d])", it.SKU, first)}
			} else {
				firstIndex[it.SKU] = i
			}
		}

		if it.Qty < 1 || it.Qty > maxItemQty {
			fields[qtyKey] = []string{fmt.Sprintf("must be an integer between 1 and %d", maxItemQty)}
		}
	}

	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

type productRow struct {
	ID       int
	SKU      string
	Name     string
	IsActive bool
}

// Create places an order in one transaction. Steps:
//  1. Validate and look up every SKU (no writes yet).
//  2. Decrement stock per item in SKU order using a guarded UPDATE. The
//     guard (stock >= qty) runs inside the UPDATE, so there is no SELECT-then-
//     UPDATE race. Consistent SKU order prevents deadlocks between orders.
//  3. Insert the order, its items, and one `out` movement per item.
//  4. Commit. Any failure rolls back and nothing is visible.
func (s *Service) Create(ctx context.Context, in CreateInput) (Order, error) {
	if err := in.Validate(); err != nil {
		return Order{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin create order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	products, err := lookupProducts(ctx, tx, in.Items)
	if err != nil {
		return Order{}, err
	}
	if err := validateProducts(in.Items, products); err != nil {
		return Order{}, err
	}

	// Process in SKU order to keep lock acquisition consistent across orders.
	sequence := make([]int, len(in.Items))
	for i := range sequence {
		sequence[i] = i
	}
	sort.SliceStable(sequence, func(a, b int) bool {
		return in.Items[sequence[a]].SKU < in.Items[sequence[b]].SKU
	})

	lines := make([]Item, len(in.Items))
	productIDs := make([]int, len(in.Items))
	total := 0
	for _, idx := range sequence {
		req := in.Items[idx]
		p := products[req.SKU]

		unitPrice, err := decrementStock(ctx, tx, p, req, idx)
		if err != nil {
			return Order{}, err
		}
		line := Item{
			SKU:       p.SKU,
			Name:      p.Name,
			Qty:       req.Qty,
			UnitPrice: unitPrice,
			LineTotal: unitPrice * req.Qty,
		}
		lines[idx] = line
		productIDs[idx] = p.ID
		total += line.LineTotal
	}
	if total > math.MaxInt32 {
		return Order{}, apperr.Validation(map[string][]string{
			"items": {"order total exceeds the maximum allowed"},
		})
	}

	var header Order
	err = tx.QueryRow(ctx,
		`INSERT INTO sales_orders (customer, total) VALUES ($1, $2)
		 RETURNING id, customer, status, total, created_at`,
		in.Customer, total,
	).Scan(&header.ID, &header.Customer, &header.Status, &header.Total, &header.CreatedAt)
	if err != nil {
		return Order{}, fmt.Errorf("insert order: %w", err)
	}

	note := fmt.Sprintf("order #%d", header.ID)
	for i, line := range lines {
		if _, err := tx.Exec(ctx,
			`INSERT INTO sales_order_items (order_id, sku, qty, unit_price) VALUES ($1, $2, $3, $4)`,
			header.ID, line.SKU, line.Qty, line.UnitPrice,
		); err != nil {
			return Order{}, fmt.Errorf("insert order item: %w", err)
		}
		if err := ledger.Record(ctx, tx, productIDs[i], ledger.TypeOut, line.Qty, note); err != nil {
			return Order{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit create order: %w", err)
	}

	header.Items = lines
	sortItems(header.Items)
	return header, nil
}

// decrementStock is the only place an order reduces stock. On failure it reads
// the row again to tell "inactive" and "insufficient" apart.
func decrementStock(ctx context.Context, tx pgx.Tx, p productRow, req ItemInput, idx int) (int, error) {
	var unitPrice int
	err := tx.QueryRow(ctx,
		`UPDATE products
		    SET stock = stock - $2
		  WHERE id = $1 AND stock >= $2 AND is_active
		  RETURNING price`,
		p.ID, req.Qty,
	).Scan(&unitPrice)
	if err == nil {
		return unitPrice, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf("decrement stock for product %d: %w", p.ID, err)
	}

	// The guard failed. Re-read the row to report why.
	var stock int
	var active bool
	err = tx.QueryRow(ctx, `SELECT stock, is_active FROM products WHERE id = $1`, p.ID).Scan(&stock, &active)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return 0, unknownSKU(idx)
	case err != nil:
		return 0, fmt.Errorf("re-read product %d: %w", p.ID, err)
	case !active:
		return 0, inactiveSKU(idx)
	default:
		return 0, apperr.InsufficientStock(p.SKU, stock)
	}
}

// lookupProducts loads all requested SKUs in one query. Keyed by SKU.
func lookupProducts(ctx context.Context, tx pgx.Tx, items []ItemInput) (map[string]productRow, error) {
	skus := make([]string, 0, len(items))
	for _, it := range items {
		skus = append(skus, it.SKU)
	}
	rows, err := tx.Query(ctx,
		`SELECT id, sku, name, is_active FROM products WHERE sku = ANY($1)`, skus)
	if err != nil {
		return nil, fmt.Errorf("lookup products: %w", err)
	}
	defer rows.Close()

	out := make(map[string]productRow, len(items))
	for rows.Next() {
		var p productRow
		if err := rows.Scan(&p.ID, &p.SKU, &p.Name, &p.IsActive); err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		out[p.SKU] = p
	}
	return out, rows.Err()
}

// validateProducts reports unknown and inactive SKUs as 400s, before any write.
func validateProducts(items []ItemInput, products map[string]productRow) error {
	fields := map[string][]string{}
	for i, it := range items {
		p, ok := products[it.SKU]
		key := fmt.Sprintf("items[%d].sku", i)
		switch {
		case !ok:
			fields[key] = []string{"unknown sku"}
		case !p.IsActive:
			fields[key] = []string{"product is inactive and cannot be ordered"}
		}
	}
	if len(fields) > 0 {
		return apperr.Validation(fields)
	}
	return nil
}

func unknownSKU(idx int) error {
	return apperr.Validation(map[string][]string{
		fmt.Sprintf("items[%d].sku", idx): {"unknown sku"},
	})
}

func inactiveSKU(idx int) error {
	return apperr.Validation(map[string][]string{
		fmt.Sprintf("items[%d].sku", idx): {"product is inactive and cannot be ordered"},
	})
}

// Cancel marks an order cancelled and restores its stock with `in` movements.
// The guarded status UPDATE makes double cancellation safe under concurrency.
func (s *Service) Cancel(ctx context.Context, id int) (Order, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Order{}, fmt.Errorf("begin cancel order: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var o Order
	err = tx.QueryRow(ctx,
		`UPDATE sales_orders
		    SET status = 'CANCELLED', cancelled_at = now()
		  WHERE id = $1 AND status = 'CREATED'
		  RETURNING id, customer, status, total, created_at, cancelled_at`, id,
	).Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, s.cancelRejectedReason(ctx, id)
	}
	if err != nil {
		return Order{}, fmt.Errorf("cancel order %d: %w", id, err)
	}

	lines, err := loadLines(ctx, tx, id)
	if err != nil {
		return Order{}, err
	}
	note := fmt.Sprintf("cancel order #%d", id)
	for _, l := range lines {
		if _, err := tx.Exec(ctx,
			`UPDATE products SET stock = stock + $2 WHERE id = $1`, l.productID, l.Qty,
		); err != nil {
			return Order{}, fmt.Errorf("restore stock for product %d: %w", l.productID, err)
		}
		if err := ledger.Record(ctx, tx, l.productID, ledger.TypeIn, l.Qty, note); err != nil {
			return Order{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Order{}, fmt.Errorf("commit cancel order: %w", err)
	}
	o.Items = items(lines)
	return o, nil
}

// cancelRejectedReason explains why the status guard matched no row.
func (s *Service) cancelRejectedReason(ctx context.Context, id int) error {
	var status string
	err := s.pool.QueryRow(ctx, `SELECT status FROM sales_orders WHERE id = $1`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.NotFound("order")
	}
	if err != nil {
		return fmt.Errorf("read order %d status: %w", id, err)
	}
	if status == StatusCancelled {
		return apperr.Conflict("ORDER_ALREADY_CANCELLED", "order is already cancelled")
	}
	return apperr.Internal()
}

// Get returns an order with its items, or apperr.NotFound.
func (s *Service) Get(ctx context.Context, id int) (Order, error) {
	var o Order
	err := s.pool.QueryRow(ctx,
		`SELECT id, customer, status, total, created_at, cancelled_at
		   FROM sales_orders WHERE id = $1`, id,
	).Scan(&o.ID, &o.Customer, &o.Status, &o.Total, &o.CreatedAt, &o.CancelledAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, apperr.NotFound("order")
	}
	if err != nil {
		return Order{}, fmt.Errorf("get order %d: %w", id, err)
	}
	lines, err := loadLines(ctx, s.pool, id)
	if err != nil {
		return Order{}, err
	}
	o.Items = items(lines)
	return o, nil
}

// line couples an Item with the product id needed for stock restoration.
type line struct {
	Item
	productID int
}

func loadLines(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, orderID int) ([]line, error) {
	rows, err := q.Query(ctx, `
		SELECT p.id, i.sku, p.name, i.qty, i.unit_price
		  FROM sales_order_items i
		  JOIN products p ON p.sku = i.sku
		 WHERE i.order_id = $1
		 ORDER BY i.sku`, orderID)
	if err != nil {
		return nil, fmt.Errorf("load order %d items: %w", orderID, err)
	}
	defer rows.Close()

	var out []line
	for rows.Next() {
		var l line
		if err := rows.Scan(&l.productID, &l.SKU, &l.Name, &l.Qty, &l.UnitPrice); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		l.LineTotal = l.UnitPrice * l.Qty
		out = append(out, l)
	}
	return out, rows.Err()
}

func items(lines []line) []Item {
	out := make([]Item, 0, len(lines))
	for _, l := range lines {
		out = append(out, l.Item)
	}
	return out
}

func sortItems(items []Item) {
	sort.SliceStable(items, func(a, b int) bool { return items[a].SKU < items[b].SKU })
}
