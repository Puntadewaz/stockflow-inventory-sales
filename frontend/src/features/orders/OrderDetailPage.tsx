import { useRef } from 'react';
import { useCancelOrder, useOrder } from '../../api/queries';
import { Button, ErrorState, Skeleton, StatusBadge } from '../../components/ui';
import { describeError } from '../../lib/errors';
import { formatDateTime, formatIDR } from '../../lib/format';

interface Props {
  orderId: number;
  onBack: () => void;
}

export function OrderDetailPage({ orderId, onBack }: Props) {
  const order = useOrder(orderId);
  const cancel = useCancelOrder(orderId);
  const confirmRef = useRef<HTMLDialogElement>(null);

  function openConfirm() {
    confirmRef.current?.showModal();
  }

  function closeConfirm() {
    confirmRef.current?.close();
  }

  return (
    <div className="page">
      <header className="page__header">
        <div>
          <h1>Order #{orderId}</h1>
        </div>
        <Button onClick={onBack}>Back to products</Button>
      </header>

      {order.isPending && (
        <div className="panel" aria-busy="true">
          <Skeleton height="1.5em" width="40%" />
          <Skeleton height="6em" />
        </div>
      )}

      {order.isError && <ErrorState message={describeError(order.error)} onRetry={() => void order.refetch()} />}

      {order.data && (
        <section className="panel">
          <dl className="facts">
            <div>
              <dt>Customer</dt>
              <dd>{order.data.customer}</dd>
            </div>
            <div>
              <dt>Status</dt>
              <dd>
                {order.data.status === 'CREATED' ? (
                  <StatusBadge tone="success">Created</StatusBadge>
                ) : (
                  <StatusBadge tone="muted">Cancelled</StatusBadge>
                )}
              </dd>
            </div>
            <div>
              <dt>Placed</dt>
              <dd>{formatDateTime(order.data.created_at)}</dd>
            </div>
            <div>
              <dt>Total</dt>
              <dd className="num-strong">{formatIDR(order.data.total)}</dd>
            </div>
          </dl>

          <div className="table-wrap">
            <table className="table">
              <caption className="visually-hidden">Order items</caption>
              <thead>
                <tr>
                  <th scope="col">SKU</th>
                  <th scope="col">Product</th>
                  <th scope="col" className="num">Qty</th>
                  <th scope="col" className="num">Unit price</th>
                  <th scope="col" className="num">Line total</th>
                </tr>
              </thead>
              <tbody>
                {order.data.items.map((item) => (
                  <tr key={item.sku}>
                    <td className="mono">{item.sku}</td>
                    <td>{item.name}</td>
                    <td className="num">{item.qty}</td>
                    <td className="num">{formatIDR(item.unit_price)}</td>
                    <td className="num">{formatIDR(item.line_total)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>

          {order.data.status === 'CREATED' && (
            <div className="form__footer">
              <p className="muted">Cancelling returns the items to stock.</p>
              <Button variant="danger" onClick={openConfirm} disabled={cancel.isPending}>
                Cancel order
              </Button>
            </div>
          )}

          {cancel.isSuccess && (
            <p className="banner banner--success" role="status">
              Order cancelled. Stock has been restored.
            </p>
          )}
          {cancel.isError && (
            <div className="banner banner--error" role="alert">
              <p>{describeError(cancel.error)}</p>
            </div>
          )}
        </section>
      )}

      <dialog ref={confirmRef} className="dialog" aria-labelledby="cancel-title"
      >
        <div className="dialog__body">
          <h2 id="cancel-title" className="dialog__title">
            Cancel this order?
          </h2>
          <p>Each item goes back into stock. This cannot be undone.</p>
          <div className="dialog__actions">
            <Button onClick={closeConfirm}>Keep order</Button>
            <Button
              variant="danger"
              disabled={cancel.isPending}
              onClick={() => {
                cancel.mutate(undefined, { onSettled: closeConfirm });
              }}
            >
              {cancel.isPending ? 'Cancelling…' : 'Yes, cancel order'}
            </Button>
          </div>
        </div>
      </dialog>
    </div>
  );
}
