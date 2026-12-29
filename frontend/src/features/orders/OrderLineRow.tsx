import { useId } from 'react';
import { useProductStock } from '../../api/queries';
import type { Product } from '../../api/types';
import { Button, FieldError } from '../../components/ui';
import { stockStatus } from '../../lib/stock';
import { isPositiveInteger } from '../../lib/validation';
import { ProductCombobox } from './ProductCombobox';

/** One order line in the form. `key` is stable so React keeps focus and state when lines are removed. */
export interface DraftLine {
  key: number;
  product: Product | null;
  qty: string;
}

interface Props {
  index: number;
  line: DraftLine;
  takenIds: ReadonlySet<number>;
  errors: { sku?: string; qty?: string };
  /** A 409 for this line's SKU. Replaces the live status until the user changes the line. */
  conflict?: string;
  disabled: boolean;
  canRemove: boolean;
  onSelect: (product: Product) => void;
  onQtyChange: (qty: string) => void;
  onRemove: () => void;
  registerSku: (el: HTMLInputElement | null) => void;
  registerQty: (el: HTMLInputElement | null) => void;
}

/**
 * One line of the order. Stock is fetched once when a product is chosen. Quantity
 * is checked against that value locally on every keystroke, with no request.
 * It only informs the user; the server decides on submit.
 */
export function OrderLineRow({
  index,
  line,
  takenIds,
  errors,
  conflict,
  disabled,
  canRemove,
  onSelect,
  onQtyChange,
  onRemove,
  registerSku,
  registerQty,
}: Props) {
  const uid = useId();
  const statusId = `${uid}-stock`;
  const skuErrId = `${uid}-sku-err`;
  const qtyErrId = `${uid}-qty-err`;

  const productId = line.product?.id ?? null;
  const stock = useProductStock(productId);

  const qtyNum = isPositiveInteger(line.qty) ? Number(line.qty) : null;

  const status = stockStatus({
    selected: line.product !== null,
    stock: stock.data?.stock,
    loading: stock.isPending,
    error: stock.isError,
    qty: qtyNum,
  });

  const shown = conflict
    ? { text: conflict, tone: 'danger' as const, icon: '✕' }
    : status
      ? { text: status.text, tone: status.tone, icon: status.icon }
      : null;
  const rowTone = shown?.tone === 'danger' ? 'line--danger' : shown?.tone === 'warning' ? 'line--warning' : '';

  const describedBy = [shown ? statusId : null, errors.qty ? qtyErrId : null].filter(Boolean).join(' ') || undefined;

  return (
    <li className={`line ${rowTone}`}>
      <div className="field">
        <label className="field__label" htmlFor={`${uid}-sku`}>
          Product
        </label>
        <ProductCombobox
          inputId={`${uid}-sku`}
          label={`Product for item ${index + 1}`}
          selected={line.product}
          takenIds={takenIds}
          disabled={disabled}
          invalid={Boolean(errors.sku || conflict)}
          describedBy={shown ? statusId : undefined}
          inputRef={registerSku}
          onSelect={onSelect}
        />
        <FieldError id={skuErrId} message={errors.sku} />
        {shown && (
          <p id={statusId} className={`stock-status stock-status--${shown.tone}`} aria-live="polite">
            <span aria-hidden="true">{shown.icon}</span>
            <span>{shown.text}</span>
          </p>
        )}
      </div>

      <div className="field">
        <label className="field__label" htmlFor={`${uid}-qty`}>
          Qty
        </label>
        <input
          id={`${uid}-qty`}
          ref={registerQty}
          className="input"
          inputMode="numeric"
          autoComplete="off"
          value={line.qty}
          disabled={disabled}
          aria-invalid={Boolean(errors.qty || conflict) || undefined}
          aria-describedby={describedBy}
          onChange={(e) => onQtyChange(e.target.value)}
        />
        <FieldError id={qtyErrId} message={errors.qty} />
      </div>

      <Button variant="ghost" onClick={onRemove} disabled={disabled || !canRemove} aria-label={`Remove item ${index + 1}`}>
        Remove
      </Button>
    </li>
  );
}
