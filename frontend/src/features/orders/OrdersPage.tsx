import { useState } from 'react';
import { useOrders } from '../../api/queries';
import type { OrderStatus, OrderSummary } from '../../api/types';
import { Button, EmptyState, ErrorState, Skeleton } from '../../components/ui';
import { describeError } from '../../lib/errors';
import { formatDateTime, formatIDR } from '../../lib/format';
import { CreateOrderSheet } from './CreateOrderSheet';
import { OrderDetailSheet } from './OrderDetailSheet';
import { OrderStatusBadge } from './OrderStatusBadge';

const PAGE_SIZE = 20;

type StatusFilter = 'all' | OrderStatus;

const FILTERS: { value: StatusFilter; label: string }[] = [
  { value: 'all', label: 'All' },
  { value: 'CREATED', label: 'Placed' },
  { value: 'CANCELLED', label: 'Cancelled' },
];

/**
 * Orders list, with the create and detail sheets on the same page. Creating an
 * order keeps the user here: the new order appears at the top of the list.
 */
export function OrdersPage() {
  const [filter, setFilter] = useState<StatusFilter>('all');
  const [page, setPage] = useState(1);
  const [creating, setCreating] = useState(false);
  const [detailId, setDetailId] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const orders = useOrders({
    status: filter === 'all' ? undefined : filter,
    page,
    limit: PAGE_SIZE,
  });

  const total = orders.data?.total ?? 0;
  const pageCount = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const activeLabel = FILTERS.find((f) => f.value === filter)?.label ?? null;

  function changeFilter(next: StatusFilter) {
    setFilter(next);
    setPage(1);
  }

  return (
    <div className="page">
      <header className="page__header">
        <h1>Orders</h1>
        <Button variant="primary" onClick={() => setCreating(true)}>
          New order
        </Button>
      </header>

      {notice && (
        <p className="banner banner--success" role="status">
          {notice}
        </p>
      )}

      <div className="toolbar">
        <div className="segmented" role="radiogroup" aria-label="Filter orders">
          {FILTERS.map((f) => (
            <label key={f.value} className="segmented__option">
              <input
                type="radio"
                name="order-status"
                value={f.value}
                checked={filter === f.value}
                onChange={() => changeFilter(f.value)}
              />
              <span>{f.label}</span>
            </label>
          ))}
        </div>
      </div>

      <OrderList
        isLoading={orders.isPending}
        error={orders.isError ? orders.error : null}
        onRetry={() => void orders.refetch()}
        orders={orders.data?.data}
        emptyFilterLabel={filter === 'all' ? null : activeLabel}
        onNew={() => setCreating(true)}
        onOpen={setDetailId}
      />

      {orders.data && total > 0 && (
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

      {creating && (
        <CreateOrderSheet
          onClose={() => setCreating(false)}
          onCreated={(order) => {
            setCreating(false);
            setFilter('all');
            setPage(1);
            setNotice(`Order #${order.id} placed.`);
          }}
        />
      )}

      {detailId !== null && <OrderDetailSheet orderId={detailId} onClose={() => setDetailId(null)} />}
    </div>
  );
}

function OrderList({
  orders,
  isLoading,
  error,
  onRetry,
  emptyFilterLabel,
  onNew,
  onOpen,
}: {
  orders: OrderSummary[] | undefined;
  isLoading: boolean;
  error: unknown;
  onRetry: () => void;
  emptyFilterLabel: string | null;
  onNew: () => void;
  onOpen: (id: number) => void;
}) {
  if (error) {
    return <ErrorState message={describeError(error)} onRetry={onRetry} />;
  }

  if (isLoading) {
    return (
      <div className="order-list" aria-busy="true">
        {Array.from({ length: 5 }, (_, i) => (
          <div key={i} className="order-row" aria-hidden="true">
            <Skeleton height="1.4em" />
          </div>
        ))}
      </div>
    );
  }

  if (!orders || orders.length === 0) {
    if (emptyFilterLabel) {
      return <EmptyState title={`No ${emptyFilterLabel} orders.`} />;
    }
    return (
      <EmptyState title="No orders yet.">
        <Button variant="primary" onClick={onNew}>
          New order
        </Button>
      </EmptyState>
    );
  }

  return (
    <ul className="order-list">
      {orders.map((o) => (
        <li key={o.id}>
          <button type="button" className="order-row" onClick={() => onOpen(o.id)}>
            <span className="order-row__id">#{o.id}</span>
            <span className="order-row__customer">
              {o.customer}
              <span className="order-row__meta">
                {' '}
                · {o.item_count === 1 ? '1 item' : `${o.item_count} items`} · {formatDateTime(o.created_at)}
              </span>
            </span>
            <span className="order-row__total">{formatIDR(o.total)}</span>
            <span className="order-row__status">
              <OrderStatusBadge status={o.status} />
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
