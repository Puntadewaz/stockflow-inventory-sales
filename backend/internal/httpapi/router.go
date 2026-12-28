// Package httpapi assembles the HTTP router and middleware chain.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/httpx"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/inventory"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/order"
	"github.com/Puntadewaz/stockflow-inventory-sales/backend/internal/product"
)

// requestTimeout bounds every request, including its database work.
const requestTimeout = 5 * time.Second

type Deps struct {
	Logger    *slog.Logger
	Pool      *pgxpool.Pool
	Products  *product.Service
	Inventory *inventory.Service
	Orders    *order.Service
}

// NewRouter returns the root handler with middleware applied outermost-first:
// request ID, panic recovery, access log, then a timeout.
func NewRouter(d Deps) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := d.Pool.Ping(ctx); err != nil {
			httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
			return
		}
		httpx.JSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	product.NewHandler(d.Products, d.Logger).RegisterRoutes(mux)
	inventory.NewHandler(d.Inventory, d.Logger).RegisterRoutes(mux)
	order.NewHandler(d.Orders, d.Logger).RegisterRoutes(mux)

	var h http.Handler = mux
	h = httpx.Timeout(requestTimeout, h)
	h = httpx.AccessLog(d.Logger, h)
	h = httpx.Recover(d.Logger, h)
	h = httpx.RequestID(h)
	return h
}
