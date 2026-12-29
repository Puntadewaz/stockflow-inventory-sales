import type { OrderStatus } from '../../api/types';
import { StatusBadge } from '../../components/ui';

/**
 * Backend has one successful state (CREATED), shown as "Placed". Labels are
 * English to match the rest of the UI; keep OrdersPage filter labels in sync.
 */
export function OrderStatusBadge({ status }: { status: OrderStatus }) {
  return status === 'CREATED' ? (
    <StatusBadge tone="success" icon="●">
      Placed
    </StatusBadge>
  ) : (
    <StatusBadge tone="muted" icon="◌">
      Cancelled
    </StatusBadge>
  );
}
