# StockFlow

A small inventory and sales app: manage products, adjust stock, and record sales orders that consume stock.

- **Backend:** Go (`net/http`, `pgx/v5`) on PostgreSQL. No ORM; SQL is written by hand.
- **Frontend:** React + TypeScript (strict), Vite, TanStack Query.
- **Layout:** `backend/`, `frontend/`, `docker-compose.yml`, `README.md`.

## Quick start

Requirements: Docker with Compose v2.

```bash
docker compose up --build
```

Services start in this order:

1. `db`: PostgreSQL 17 on `127.0.0.1:5432` (dev credentials, local only).
2. `migrate`: applies the schema, then loads 12 demo products and 2 sample orders on an empty database. It exits when done.
3. `api`: the HTTP API on `http://127.0.0.1:8080`.

Check it:

```bash
curl -s http://127.0.0.1:8080/readyz
curl -s "http://127.0.0.1:8080/api/products?status=low_stock"
```

### Frontend (dev)

Needs a current Node.js LTS, with the API running on `:8080`:

```bash
cd frontend
npm install
npm run dev          # http://localhost:5173, /api is proxied to :8080
```

The browser only calls same-origin `/api/*`, so no CORS setup is needed. Set `VITE_API_PROXY_TARGET` if the API runs elsewhere.

### Without Docker

```bash
createdb stockflow
cd backend
export DATABASE_URL='postgres://USER:PASS@localhost:5432/stockflow?sslmode=disable'
go run ./cmd/migrate          # migrate + seed (seed runs only on an empty catalogue)
go run ./cmd/api              # listens on :8080 (HTTP_ADDR to change)
```

## Tests

### Backend

The integration tests run against a real PostgreSQL database, not mocks. They are skipped unless `TEST_DATABASE_URL` is set. The helper truncates tables, so it refuses any database whose name does not contain `test`. Never point it at the development database.

```bash
createdb stockflow_test
cd backend
export TEST_DATABASE_URL='postgres://USER:PASS@localhost:5432/stockflow_test?sslmode=disable'
go test -race -count=1 -p 1 ./...
```

`-p 1` is required. Test packages share one database and would truncate each other's data if they ran in parallel.

What the suite covers:

| Requirement | Test |
| --- | --- |
| Insufficient stock on any item writes nothing (no order, no items, no movement, no decrement of earlier items) | `order.TestCreateOrder_InsufficientStockWritesNothing` |
| Happy path: stock decremented, `out` movements written, total computed on the server | `order.TestCreateOrder_HappyPath` |
| Validation failures (empty items, qty ≤ 0, duplicate SKU, unknown SKU, inactive product, missing customer) write nothing | `order.TestCreateOrder_ValidationRejectsWithoutWriting` |
| 20 concurrent orders for 5 units: exactly 5 succeed, 15 get 409, final stock 0 | `order.TestCreateOrder_ConcurrentOversellNeverGoesNegative` |
| Cancel restores stock; double cancel is 409; unknown order is 404 | `order.TestCancelOrder` |
| Out-adjustment that overdraws is rejected with no write | `inventory.TestAdjust_OutOverdrawWritesNothing` |
| PUT never changes SKU or stock; product with history cannot be deleted | `product.TestUpdate_DoesNotTouchStockOrSKU`, `product.TestDelete_ProductWithHistoryIsConflict` |
| Price is required (missing price is an error, not 0) | `product.TestCreateInput_PriceIsRequired`, `product.TestUpdateInput_PriceIsRequired` |

### Frontend

```bash
cd frontend
npm test          # Vitest: formatting, validation rules, API error mapping
npm run build     # type-check (strict) + production build
```

## API

All responses are JSON. Snake_case field names.

- Success, single item: `{"data": {...}}`
- Success, list: `{"data": [...], "page": 1, "limit": 20, "total": 12}`
- Error: `{"error": {"code": "...", "message": "...", "requestId": "...", ...}}`. Validation errors add `"fields": {"items[0].qty": ["..."]}`. `INSUFFICIENT_STOCK` adds `"sku"` and `"available"` at the same level as `code`.

Error codes: `VALIDATION_FAILED` (400), `INVALID_JSON` (400), `PAYLOAD_TOO_LARGE` (413), `NOT_FOUND` (404), `INSUFFICIENT_STOCK` (409), `PRODUCT_HAS_HISTORY` (409), `ORDER_ALREADY_CANCELLED` (409), `INTERNAL_ERROR` (500). Internal details are logged with the `requestId` and never sent to the client.

| Method | Path | Success | Notes |
| --- | --- | --- | --- |
| GET | `/api/products?search=&status=&sort=&order=&page=&limit=` | 200 | `status`: `all` \| `active` \| `inactive` \| `low_stock` (stock ≤ 10). `sort`: `sku` \| `name` \| `price` \| `stock` \| `created_at`. `limit` max 100. Each item has `last_movement_at` (ISO string or `null`). |
| GET | `/api/products/summary` | 200 | `total_products`, `active_products`, `total_stock_value`, `low_stock_count`, `low_stock_limit` |
| POST | `/api/products` | 201 | `sku`, `name`, `price` required. `stock` and `is_active` optional. Initial stock is recorded as an `in` movement. |
| GET | `/api/products/{id}` | 200 | 404 if missing |
| PUT | `/api/products/{id}` | 200 | Only `name`, `price`, `is_active` (required: `name`, `price`). Any other field, including `sku` or `stock`, returns 400 `INVALID_JSON`. |
| DELETE | `/api/products/{id}` | 204 | 409 `PRODUCT_HAS_HISTORY` if any movement exists |
| POST | `/api/products/{id}/stock` | 201 | Body `{"type": "in" \| "out", "qty": n, "note": "..."}`. 409 `INSUFFICIENT_STOCK` on overdraw, with no movement written. |
| GET | `/api/products/{id}/movements?page=&limit=` | 200 | Newest first |
| POST | `/api/orders` | 201 | Body `{"customer": "...", "items": [{"sku": "...", "qty": n}]}`. Prices come from the server. |
| GET | `/api/orders/{id}` | 200 | Order with items |
| POST | `/api/orders/{id}/cancel` | 200 | Restores stock. 409 `ORDER_ALREADY_CANCELLED` on a second call. |
| GET | `/healthz`, `/readyz` | 200 / 503 | Liveness and readiness (DB ping) |

### curl examples

```bash
B=http://127.0.0.1:8080

# List active products, search "kopi", 10 per page
curl -s "$B/api/products?search=kopi&status=active&limit=10"

# Create a product
curl -s -X POST $B/api/products -H 'Content-Type: application/json' \
  -d '{"sku":"PEN-BIRU-01","name":"Pulpen Biru","price":3500,"stock":50}'

# Restock 20 units
curl -s -X POST $B/api/products/1/stock -H 'Content-Type: application/json' \
  -d '{"type":"in","qty":20,"note":"supplier delivery"}'

# Create an order (the server calculates the total)
curl -s -X POST $B/api/orders -H 'Content-Type: application/json' \
  -d '{"customer":"Toko Berkah Jaya","items":[{"sku":"KOPI-ARB-1KG","qty":2},{"sku":"GULA-PAS-1KG","qty":5}]}'

# Overdraw: 409 with the failing sku and available quantity, and nothing is written
curl -s -X POST $B/api/orders -H 'Content-Type: application/json' \
  -d '{"customer":"Test","items":[{"sku":"KOPI-ROB-500G","qty":999}]}'

# Cancel order 1 (stock is restored)
curl -s -X POST $B/api/orders/1/cancel
```

## Design decisions

**Order creation is one transaction, and stock is guarded inside the UPDATE.**
1. Validate the input, and look up every SKU, before writing anything. Unknown and inactive SKUs return 400.
2. Process items in SKU order: `UPDATE products SET stock = stock - $2 WHERE id = $1 AND stock >= $2 AND is_active RETURNING price`. The guard runs inside the UPDATE, so there is no SELECT-then-UPDATE race. Sorting by SKU gives every order the same lock order, which prevents deadlocks.
3. If the guard matches no row, read the row again to report why (`INSUFFICIENT_STOCK` with `sku` and `available`, or inactive). The returned error rolls back the whole transaction. Nothing is written.
4. Insert the order, its items, and one `out` movement per item, then commit.

The price comes from the `UPDATE ... RETURNING price`, which reads the row under its lock, so the client never supplies a price.

**Stock movements are the audit trail.** Every change to `products.stock` goes through `internal/ledger` in the same transaction as the UPDATE. Initial stock, adjustments, orders, and cancellations all create a movement. The seed data follows the same rule.

**`last_movement_at` is derived, not stored.** It comes from `LEFT JOIN LATERAL (SELECT max(created_at) ...)`, backed by the index on `stock_movements (product_id, created_at DESC)`. A stored column could drift from the history; a derived value cannot.

**Product deletion is guarded twice.** The delete takes a row lock, checks for movements, and returns `PRODUCT_HAS_HISTORY` if any exist. If an order references the SKU, the `sales_order_items.sku` foreign key rejects the delete too, and that error maps to the same code.

**Cancel is safe under concurrency.** The status change is `UPDATE ... WHERE status = 'CREATED'`. Only one of two concurrent cancels matches the row, so stock is restored once. The schema also enforces `status = 'CANCELLED' <=> cancelled_at IS NOT NULL`.

**Money is integer IDR.** No floats. Prices and totals are capped so line totals cannot overflow `INTEGER`.

**Validation is layered.** The frontend validates for fast feedback. The API enforces the same rules, and its response is authoritative. Unknown JSON fields are rejected, so a client cannot set server-owned fields such as `stock` or `total`.

**Summary figures are computed on the server.** `total_stock_value` is the sum of `price × stock` over all products, including inactive ones (the stock still exists). `low_stock_count` counts all products with stock ≤ 10, active or not. The frontend displays these values and does not recompute them from a page of results.

**Migrations are forward-only.** `internal/platform/database/migrations/*.sql` are embedded and applied in one transaction under an advisory lock. A failed migration leaves the schema unchanged. There are no down migrations. Rollback means restoring a backup or shipping a new forward migration. Destructive changes should follow expand → migrate → contract.

**Frontend server state is in TanStack Query.** Every mutation invalidates the product lists and summary, so the table, the cards, and the order picker refetch after a change. A 409 also refetches the catalogue so the picker shows current stock.

## Trade-offs and known gaps

Known gaps, accepted for the scope of this take-home:

- **No authentication or authorization.** Anyone who can reach the API can change stock. This is the first thing to add before any real deployment: sign-in, roles, and ownership checks on every request.
- **No rate limiting and no idempotency keys.** `Idempotency-Key` on `POST /api/orders` was left out. It was skipped on purpose. Without it, a client retry after a timeout can create a second order.
- **Error envelope is `{"error": {...}}`.** It does not use a `success`/`message` envelope.
- **Unknown routes and wrong methods** return Go's default plain-text 404 or 405, not the JSON error envelope.
- **Product picker shows at most 100 active products** (the first page sorted by SKU). A search-as-you-type picker would be the next step.
- **No deep links to orders.** The frontend uses state-based views, not a router. Refreshing the order page returns to the product list.
- **No product create/edit screens in the UI.** The CRUD endpoints exist and are tested. The UI covers the required screens only.
- **No OpenAPI document.** This README is the API contract. The next step is an OpenAPI spec with generated frontend types, so the two cannot drift.
- **Frontend tests are unit-level** (formatting, validation rules, error mapping). There are no browser end-to-end tests.
- **Stock adjustments are not repeatable.** Each request is a new movement. Retrying a timed-out "out" will remove stock twice.

## What I would improve next

1. Authentication and authorization, then rate limiting on the auth endpoints.
2. `Idempotency-Key` on order creation, stored with the response, with a unique constraint.
3. OpenAPI spec as the source of truth, with generated TypeScript types and a contract test.
4. Playwright end-to-end tests for "order fails with 409, the SKU and available quantity appear in the UI".
5. Load test on order creation (e.g. k6) to measure throughput and lock contention on hot SKUs. No performance numbers are claimed, because none have been measured.

## Time spent

Honest hours spent: <!-- Candidate: fill in your own figure. It was not measured. -->
