package order

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/apperr"
)

const (
	defaultListLimit = 20
	maxListLimit     = 100
)

// ListParams are the validated query parameters for GET /api/orders.
// Status is empty (all orders) or one of the stored statuses.
type ListParams struct {
	Status string
	Page   int
	Limit  int
}

// Summary is one row of the order list. It carries no line items; use
// GET /api/orders/{id} for those.
type Summary struct {
	ID          int        `json:"id"`
	Customer    string     `json:"customer"`
	Status      string     `json:"status"`
	Total       int        `json:"total"`
	ItemCount   int        `json:"item_count"`
	CreatedAt   time.Time  `json:"created_at"`
	CancelledAt *time.Time `json:"cancelled_at"`
}

// ListResult is one page of summaries plus the total matching count.
type ListResult struct {
	Items []Summary
	Total int
}

// ParseListParams validates raw query values, applying defaults. Unknown
// status values are rejected instead of silently returning every order.
func ParseListParams(q func(string) string) (ListParams, error) {
	p := ListParams{Status: q("status"), Page: 1, Limit: defaultListLimit}
	fields := map[string][]string{}

	switch p.Status {
	case "", StatusCreated, StatusCancelled:
	default:
		fields["status"] = []string{fmt.Sprintf("must be one of %s, %s", StatusCreated, StatusCancelled)}
	}
	if v := q("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			p.Page = n
		} else {
			fields["page"] = []string{"must be a positive integer"}
		}
	}
	if v := q("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= maxListLimit {
			p.Limit = n
		} else {
			fields["limit"] = []string{fmt.Sprintf("must be an integer between 1 and %d", maxListLimit)}
		}
	}
	if len(fields) > 0 {
		return ListParams{}, apperr.Validation(fields)
	}
	return p, nil
}

// List returns one page of orders, newest first. The count and the page share
// one WHERE clause, so the total matches the filter.
func (s *Service) List(ctx context.Context, p ListParams) (ListResult, error) {
	var where string
	var args []any
	if p.Status != "" {
		where = " WHERE o.status = $1"
		args = append(args, p.Status)
	}

	var total int
	if err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM sales_orders o"+where, args...,
	).Scan(&total); err != nil {
		return ListResult{}, fmt.Errorf("count orders: %w", err)
	}

	args = append(args, p.Limit, (p.Page-1)*p.Limit)
	query := fmt.Sprintf(`
		SELECT o.id, o.customer, o.status, o.total, o.created_at, o.cancelled_at,
		       (SELECT count(*) FROM sales_order_items i WHERE i.order_id = o.id)
		  FROM sales_orders o%s
		 ORDER BY o.created_at DESC, o.id DESC
		 LIMIT $%d OFFSET $%d`,
		where, len(args)-1, len(args),
	)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return ListResult{}, fmt.Errorf("list orders: %w", err)
	}
	defer rows.Close()

	items := make([]Summary, 0, p.Limit)
	for rows.Next() {
		var it Summary
		if err := rows.Scan(&it.ID, &it.Customer, &it.Status, &it.Total,
			&it.CreatedAt, &it.CancelledAt, &it.ItemCount); err != nil {
			return ListResult{}, fmt.Errorf("scan order: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("iterate orders: %w", err)
	}
	return ListResult{Items: items, Total: total}, nil
}
