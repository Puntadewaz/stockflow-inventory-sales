import { useId, useState } from 'react';
import { useCancelOrder, useOrder } from '../../api/queries';
import { Button, ConfirmDialog, ErrorState, Sheet, Skeleton } from '../../components/ui';
import { describeError } from '../../lib/errors';
import { formatDateTime, formatIDR } from '../../lib/format';
import { OrderStatusBadge } from './OrderStatusBadge';

interface Props {
  orderId: number;
  onClose: () => void;
}

/** Order detail with cancel. Mount means open; closing keeps the list in place. */
export function OrderDetailSheet({ orderId, onClose }: Props) {
  const titleId = useId();
  const order = useOrder(orderId);
  const cancel = useCancelOrder(orderId);
  const [confirming, setConfirming] = useState(false);

  const data = order.data;

  return (
    <>
      <Sheet
        titleId={titleId}
        title={`Order #${orderId}`}
        onRequestClose={onClose}
        footer={
          data ? (
            data.status === 'CREATED' ? (
              <div className="form__footer">
                <p className="muted">Cancelling returns the items to stock.</p>
                <Button variant="danger" onClick={() => setConfirming(true)} disabled={cancel.isPending}>
                  Cancel order
                </Button>
              </div>
            ) : (
              <p className="muted">
                Cancelled on {data.cancelled_at ? formatDateTime(data.cancelled_at) : '—'} · Stock restored.
              </p>
            )
          ) : undefined
        }
      >
        {order.isPending && (
          <div className="panel" aria-busy="true">
            <Skeleton height="1.5em" width="40%" />
            <Skeleton height="6em" />
          </div>
        )}

        {order.isError && <ErrorState message={describeError(order.error)} onRetry={() => void order.refetch()} />}

        {data && (
          <>
            <dl className="facts">
              <div>
                <dt>Customer</dt>
                <dd>{data.customer}</dd>
              </div>
              <div>
                <dt>Status</dt>
                <dd>
                  <OrderStatusBadge status={data.status} />
                </dd>
              </div>
              <div>
                <dt>Placed</dt>
                <dd>{formatDateTime(data.created_at)}</dd>
              </div>
              <div>
                <dt>Total</dt>
                <dd className="num-strong">{formatIDR(data.total)}</dd>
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
                  {data.items.map((item) => (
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
          </>
        )}
      </Sheet>

      {confirming && (
        <ConfirmDialog
          titleId={`${titleId}-cancel`}
          title="Cancel this order?"
          body="Each item goes back into stock. This cannot be undone."
          cancelLabel="Keep order"
          confirmLabel="Yes, cancel order"
          busyLabel="Cancelling…"
          busy={cancel.isPending}
          danger
          onCancel={() => setConfirming(false)}
          onConfirm={() => cancel.mutate(undefined, { onSettled: () => setConfirming(false) })}
        />
      )}
    </>
  );
}
