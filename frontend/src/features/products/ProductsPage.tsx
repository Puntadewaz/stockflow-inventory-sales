import { useState } from 'react';
import { useProducts, useSummary } from '../../api/queries';
import type { Product, ProductStatusFilter } from '../../api/types';
import { describeError } from '../../lib/errors';
import { formatIDR, formatRelative } from '../../lib/format';
import { useDebouncedValue } from '../../hooks/useDebouncedValue';
import { LOW_STOCK_LIMIT } from '../../lib/validation';
import { Button, EmptyState, ErrorState, Skeleton, StatusBadge, StockMeter } from '../../components/ui';
import { AdjustStockDialog } from './AdjustStockDialog';

const PAGE_SIZE = 20;

const FILTERS: { value: ProductStatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'active', label: 'Active' },
  { value: 'inactive', label: 'Inactive' },
  { value: 'low_stock', label: 'Low stock' },
];

export function ProductsPage() {
  const [search, setSearch] = useState('');
  const [status, setStatus] = useState<ProductStatusFilter>('all');
  const [page, setPage] = useState(1);
  const [adjusting, setAdjusting] = useState<Product | null>(null);

  const debouncedSearch = useDebouncedValue(search.trim(), 300);
  const summary = useSummary();
  const products = useProducts({
    search: debouncedSearch,
    status,
    page,
    limit: PAGE_SIZE,
    sort: 'sku',
    order: 'asc',
  });

  const total = products.data?.total ?? 0;
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE));

  function changeFilter(next: ProductStatusFilter) {
    setStatus(next);
    setPage(1);
  }

  function changeSearch(value: string) {
    setSearch(value);
    setPage(1);
  }

  return (
    <div className="page">
      <header className="page__header">
        <h1>Products</h1>
      </header>

      <section aria-labelledby="summary-heading" className="summary">
        <h2 id="summary-heading" className="visually-hidden">
          Summary
        </h2>
        {summary.isError ? (
          <ErrorState message={describeError(summary.error)} onRetry={() => void summary.refetch()} />
        ) : (
          <div className="summary__grid">
            <SummaryCard label="Total products" value={summary.data?.total_products} />
            <SummaryCard label="Active products" value={summary.data?.active_products} />
            <SummaryCard
              label="Total stock value"
              value={summary.data ? formatIDR(summary.data.total_stock_value) : undefined}
            />
            <SummaryCard
              label={`Low stock (≤ ${summary.data?.low_stock_limit ?? LOW_STOCK_LIMIT})`}
              value={summary.data?.low_stock_count}
              tone={summary.data && summary.data.low_stock_count > 0 ? 'warning' : undefined}
            />
          </div>
        )}
      </section>

      <div className="toolbar">
        <div className="field toolbar__search">
          <label htmlFor="product-search" className="visually-hidden">
            Search by SKU or name
          </label>
          <input
            id="product-search"
            type="search"
            className="input"
            placeholder="Search SKU or name"
            value={search}
            onChange={(e) => changeSearch(e.target.value)}
          />
        </div>
        <div className="segmented" role="radiogroup" aria-label="Filter products">
          {FILTERS.map((f) => (
            <label key={f.value} className="segmented__option">
              <input
                type="radio"
                name="product-status"
                value={f.value}
                checked={status === f.value}
                onChange={() => changeFilter(f.value)}
              />
              <span>{f.label}</span>
            </label>
          ))}
        </div>
      </div>

      <ProductTable
        isLoading={products.isPending}
        error={products.isError ? products.error : null}
        onRetry={() => void products.refetch()}
        products={products.data?.data}
        onAdjust={setAdjusting}
        hasFilter={debouncedSearch !== '' || status !== 'all'}
      />

      {products.data && total > 0 && (
        <nav className="pagination" aria-label="Pagination">
          <Button onClick={() => setPage((p) => Math.max(1, p - 1))} disabled={page <= 1}>
            Previous
          </Button>
          <span aria-live="polite">
            Page {page} of {pageCount}
          </span>
          <Button onClick={() => setPage((p) => Math.min(pageCount, p + 1))} disabled={page >= pageCount}>
            Next
          </Button>
        </nav>
      )}

      <AdjustStockDialog product={adjusting} onClose={() => setAdjusting(null)} />
    </div>
  );
}

function SummaryCard({
  label,
  value,
  tone,
}: {
  label: string;
  value: string | number | undefined;
  tone?: 'warning';
}) {
  return (
    <div className={`card ${tone === 'warning' ? 'card--warning' : ''}`}>
      <p className="card__label">{label}</p>
      <p className="card__value">{value ?? <Skeleton width="4ch" height="1.2em" />}</p>
    </div>
  );
}

function ProductTable({
  products,
  isLoading,
  error,
  onRetry,
  onAdjust,
  hasFilter,
}: {
  products: Product[] | undefined;
  isLoading: boolean;
  error: unknown;
  onRetry: () => void;
  onAdjust: (p: Product) => void;
  hasFilter: boolean;
}) {
  if (error) {
    return <ErrorState message={describeError(error)} onRetry={onRetry} />;
  }

  return (
    <div className="table-wrap">
      <table className="table">
        <caption className="visually-hidden">Products with stock and last movement</caption>
        <thead>
          <tr>
            <th scope="col">SKU</th>
            <th scope="col">Name</th>
            <th scope="col" className="num">Price</th>
            <th scope="col" className="num">Stock</th>
            <th scope="col">Status</th>
            <th scope="col">Last movement</th>
            <th scope="col"><span className="visually-hidden">Actions</span></th>
          </tr>
        </thead>
        <tbody>
          {isLoading &&
            Array.from({ length: 5 }, (_, i) => (
              <tr key={i} aria-hidden="true">
                <td colSpan={7}><Skeleton height="1.4em" /></td>
              </tr>
            ))}

          {!isLoading && products?.length === 0 && (
            <tr>
              <td colSpan={7}>
                <EmptyState title={hasFilter ? 'No products match these filters.' : 'No products yet.'} />
              </td>
            </tr>
          )}

          {products?.map((p) => (
            <tr key={p.id}>
              <td className="mono">{p.sku}</td>
              <td>{p.name}</td>
              <td className="num">{formatIDR(p.price)}</td>
              <td className="num">
                <span className="stock-cell">
                  <StockMeter stock={p.stock} />
                  <span className={`stock-cell__value ${p.stock <= LOW_STOCK_LIMIT ? 'text-warning' : ''}`}>{p.stock}</span>
                </span>
              </td>
              <td>
                {p.is_active ? <StatusBadge tone="success">Active</StatusBadge> : <StatusBadge tone="muted">Inactive</StatusBadge>}
              </td>
              <td className="muted">{formatRelative(p.last_movement_at)}</td>
              <td className="actions">
                <Button onClick={() => onAdjust(p)} aria-label={`Adjust stock for ${p.name}`}>
                  Adjust
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
