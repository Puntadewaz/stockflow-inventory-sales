package product

import (
	"context"
	"fmt"
	"strings"
)

const (
	defaultLimit = 20
	maxLimit     = 100
)

// Status filters accepted by GET /api/products?status=.
const (
	StatusAll      = "all"
	StatusActive   = "active"
	StatusInactive = "inactive"
	StatusLowStock = "low_stock"
)

// sortColumns is an allow-list: user input never reaches SQL unchecked.
var sortColumns = map[string]string{
	"sku":        "p.sku",
	"name":       "p.name",
	"price":      "p.price",
	"stock":      "p.stock",
	"created_at": "p.created_at",
}

// ListParams are the validated query parameters for GET /api/products.
type ListParams struct {
	Search string
	Status string
	Sort   string
	Order  string
	Page   int
	Limit  int
}

// ParseListParams validates raw query values, applying defaults.
func ParseListParams(q func(string) string) (ListParams, error) {
	p := ListParams{
		Search: strings.TrimSpace(q("search")),
		Status: valueOr(q("status"), StatusAll),
		Sort:   valueOr(q("sort"), "sku"),
		Order:  strings.ToLower(valueOr(q("order"), "asc")),
		Page:   1,
		Limit:  defaultLimit,
	}
	f := fieldErrors{}

	switch p.Status {
	case StatusAll, StatusActive, StatusInactive, StatusLowStock:
	default:
		f.add("status", "must be one of all, active, inactive, low_stock")
	}
	if _, ok := sortColumns[p.Sort]; !ok {
		f.add("sort", "must be one of sku, name, price, stock, created_at")
	}
	if p.Order != "asc" && p.Order != "desc" {
		f.add("order", "must be asc or desc")
	}
	if v := q("page"); v != "" {
		if n, ok := atoiPositive(v); ok {
			p.Page = n
		} else {
			f.add("page", "must be a positive integer")
		}
	}
	if v := q("limit"); v != "" {
		if n, ok := atoiPositive(v); ok && n <= maxLimit {
			p.Limit = n
		} else {
			f.add("limit", "must be an integer between 1 and 100")
		}
	}
	if err := f.err(); err != nil {
		return ListParams{}, err
	}
	return p, nil
}

// ListResult is one page plus the total matching count.
type ListResult struct {
	Items []Product
	Total int
}

// List runs a filtered, paginated query. Count and page use the same WHERE clause.
func (s *Service) List(ctx context.Context, p ListParams) (ListResult, error) {
	where, args := buildWhere(p)

	var total int
	if err := s.pool.QueryRow(ctx,
		"SELECT count(*) FROM products p"+where, args...,
	).Scan(&total); err != nil {
		return ListResult{}, fmt.Errorf("count products: %w", err)
	}

	args = append(args, p.Limit, (p.Page-1)*p.Limit)
	query := fmt.Sprintf(`
		SELECT p.id, p.sku, p.name, p.price, p.stock, p.is_active, p.created_at,
		       lm.last_movement_at
		  FROM products p
		  LEFT JOIN LATERAL (
		        SELECT max(m.created_at) AS last_movement_at
		          FROM stock_movements m
		         WHERE m.product_id = p.id
		  ) lm ON true%s
		 ORDER BY %s %s, p.id ASC
		 LIMIT $%d OFFSET $%d`,
		where, sortColumns[p.Sort], strings.ToUpper(p.Order), len(args)-1, len(args),
	)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return ListResult{}, fmt.Errorf("list products: %w", err)
	}
	defer rows.Close()

	items := make([]Product, 0, p.Limit)
	for rows.Next() {
		var it Product
		if err := rows.Scan(&it.ID, &it.SKU, &it.Name, &it.Price, &it.Stock, &it.IsActive,
			&it.CreatedAt, &it.LastMovementAt); err != nil {
			return ListResult{}, fmt.Errorf("scan product: %w", err)
		}
		items = append(items, it)
	}
	if err := rows.Err(); err != nil {
		return ListResult{}, fmt.Errorf("iterate products: %w", err)
	}
	return ListResult{Items: items, Total: total}, nil
}

// buildWhere returns a parameterised WHERE clause (or "") and its arguments.
func buildWhere(p ListParams) (string, []any) {
	var conds []string
	var args []any

	if p.Search != "" {
		args = append(args, "%"+escapeLike(p.Search)+"%")
		n := len(args)
		conds = append(conds, fmt.Sprintf(
			`(p.sku ILIKE $%d ESCAPE '\' OR p.name ILIKE $%d ESCAPE '\')`, n, n))
	}
	switch p.Status {
	case StatusActive:
		conds = append(conds, "p.is_active")
	case StatusInactive:
		conds = append(conds, "NOT p.is_active")
	case StatusLowStock:
		args = append(args, LowStockThreshold)
		conds = append(conds, fmt.Sprintf("p.stock <= $%d", len(args)))
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

func valueOr(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

func atoiPositive(s string) (int, bool) {
	n := 0
	if s == "" || len(s) > 9 {
		return 0, false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, n > 0
}
