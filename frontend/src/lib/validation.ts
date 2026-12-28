// Client-side validation exists for fast feedback only. The API validates the
// same rules again and its response is authoritative.

export type FieldErrors = Partial<Record<string, string>>;

export const MAX_ORDER_ITEMS = 50;
export const MAX_ITEM_QTY = 10_000;
export const MAX_ADJUST_QTY = 1_000_000;
export const MAX_NOTE_LEN = 200;
export const MAX_CUSTOMER_LEN = 120;
/** Must match product.LowStockThreshold on the backend. */
export const LOW_STOCK_LIMIT = 10;

export function isPositiveInteger(value: string): boolean {
  return /^\d+$/.test(value) && Number(value) >= 1;
}

export function validateAdjust(input: {
  qty: string;
  note: string;
}): FieldErrors {
  const errors: FieldErrors = {};
  if (!isPositiveInteger(input.qty) || Number(input.qty) > MAX_ADJUST_QTY) {
    errors.qty = `Enter a whole number from 1 to ${MAX_ADJUST_QTY.toLocaleString('en-US')}.`;
  }
  if (input.note.trim().length > MAX_NOTE_LEN) {
    errors.note = `Note must be ${MAX_NOTE_LEN} characters or fewer.`;
  }
  return errors;
}

export interface OrderLineInput {
  sku: string;
  qty: string;
}

/** Errors keyed "customer", "lines[i].sku", "lines[i].qty", "lines". */
export function validateOrder(input: {
  customer: string;
  lines: OrderLineInput[];
}): FieldErrors {
  const errors: FieldErrors = {};
  const customer = input.customer.trim();
  if (customer === '') errors.customer = 'Customer name is required.';
  else if (customer.length > MAX_CUSTOMER_LEN) {
    errors.customer = `Customer name must be ${MAX_CUSTOMER_LEN} characters or fewer.`;
  }

  if (input.lines.length === 0) errors.lines = 'Add at least one item.';
  if (input.lines.length > MAX_ORDER_ITEMS) {
    errors.lines = `An order can have at most ${MAX_ORDER_ITEMS} items.`;
  }

  const seen = new Set<string>();
  input.lines.forEach((line, i) => {
    if (line.sku === '') {
      errors[`lines[${i}].sku`] = 'Choose a product.';
    } else if (seen.has(line.sku)) {
      errors[`lines[${i}].sku`] = 'This product is already in the order.';
    } else {
      seen.add(line.sku);
    }
    if (!isPositiveInteger(line.qty) || Number(line.qty) > MAX_ITEM_QTY) {
      errors[`lines[${i}].qty`] = `Enter a whole number from 1 to ${MAX_ITEM_QTY.toLocaleString('en-US')}.`;
    }
  });
  return errors;
}
