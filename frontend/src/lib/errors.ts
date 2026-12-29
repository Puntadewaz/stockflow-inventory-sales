import { ApiError } from '../api/client';

/**
 * Maps any thrown value to a human, actionable message. Codes are matched
 * here, in one place, so the UI doesn't have to parse server message text.
 */
export function describeError(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Something went wrong. Please try again.';
  switch (err.code) {
    case 'NETWORK_ERROR':
      return "Can't reach the server. Check your connection and try again.";
    case 'INTERNAL_ERROR':
    case 'UNKNOWN_ERROR':
      return 'Something went wrong on our side. Please try again.';
    case 'INSUFFICIENT_STOCK': {
      const sku = String(err.extra.sku ?? '');
      const available = Number(err.extra.available ?? 0);
      return `Not enough stock for ${sku}. Only ${available} available.`;
    }
    case 'PRODUCT_HAS_HISTORY':
      return 'This product has stock history and cannot be deleted.';
    case 'ORDER_ALREADY_CANCELLED':
      return 'This order was already cancelled.';
    default:
      return err.message;
  }
}
