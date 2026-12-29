import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import { ApiError } from '../../api/client';
import { queryKeys, useCreateOrder } from '../../api/queries';
import type { Order, Product } from '../../api/types';
import { Button, ConfirmDialog, FieldError, Sheet } from '../../components/ui';
import { describeError } from '../../lib/errors';
import { formatIDR } from '../../lib/format';
import { stockStatus } from '../../lib/stock';
import { isPositiveInteger, MAX_ORDER_ITEMS, validateOrder, type FieldErrors } from '../../lib/validation';
import { OrderLineRow, type DraftLine } from './OrderLineRow';

interface Props {
  onClose: () => void;
  onCreated: (order: Order) => void;
}

type Part = 'sku' | 'qty';

let lineKeySeed = 0;
const newLine = (): DraftLine => ({ key: ++lineKeySeed, product: null, qty: '1' });

/**
 * Create order, shown as a sheet over the Orders page. Mount means open.
 * Client checks are for speed; the server's response is authoritative.
 */
export function CreateOrderSheet({ onClose, onCreated }: Props) {
  const titleId = useId();
  const formId = useId();
  const qc = useQueryClient();
  const [customer, setCustomer] = useState('');
  const [lines, setLines] = useState<DraftLine[]>(() => [newLine()]);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  // The line the server rejected with 409, and the message to show there.
  const [conflict, setConflict] = useState<{ key: number; message: string } | null>(null);
  const [discardOpen, setDiscardOpen] = useState(false);

  const create = useCreateOrder();
  const saving = create.isPending;

  // Focus targets, keyed by line, so validation and 409 can move focus to the problem.
  const refs = useRef(new Map<number, { sku: HTMLInputElement | null; qty: HTMLInputElement | null }>());
  // A 409 arrives while the form is still disabled (saving). Focus waits for the next render.
  const pendingFocus = useRef<{ key: number; part: Part } | null>(null);
  function registerRef(key: number, part: Part, el: HTMLInputElement | null) {
    const entry = refs.current.get(key) ?? { sku: null, qty: null };
    entry[part] = el;
    refs.current.set(key, entry);
  }
  function focusLine(key: number, part: Part) {
    refs.current.get(key)?.[part]?.focus();
  }
  useEffect(() => {
    const target = pendingFocus.current;
    if (!target) return;
    pendingFocus.current = null;
    focusLine(target.key, target.part);
  }, [conflict]);

  const takenIdsFor = (key: number) =>
    new Set(lines.flatMap((l) => (l.key !== key && l.product ? [l.product.id] : [])));

  function updateLine(key: number, patch: Partial<Pick<DraftLine, 'product' | 'qty'>>) {
    setLines((prev) => prev.map((l) => (l.key === key ? { ...l, ...patch } : l)));
  }

  function removeLine(key: number) {
    setLines((prev) => prev.filter((l) => l.key !== key));
    refs.current.delete(key);
  }

  function addLine() {
    const line = newLine();
    setLines((prev) => [...prev, line]);
    // The new row's picker is focused after it renders.
    requestAnimationFrame(() => focusLine(line.key, 'sku'));
  }

  const dirty = customer.trim() !== '' || lines.some((l) => l.product !== null || l.qty !== '1');

  function requestClose() {
    if (saving) return;
    if (dirty) setDiscardOpen(true);
    else onClose();
  }

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (saving) return;

    const nextErrors = validateOrder({
      customer,
      lines: lines.map((l) => ({ sku: l.product?.sku ?? '', qty: l.qty })),
    });

    // Block a line only when the stock we already know cannot cover it. Unknown
    // stock is not blocked: the server decides.
    lines.forEach((l, i) => {
      if (!l.product || nextErrors[`lines[${i}].qty`] || !isPositiveInteger(l.qty)) return;
      const cached = qc.getQueryData<Product>(queryKeys.productStock(l.product.id));
      const status = stockStatus({
        selected: true,
        stock: cached?.stock,
        loading: false,
        error: false,
        qty: Number(l.qty),
      });
      if (status?.blocking) nextErrors[`lines[${i}].qty`] = status.text;
    });

    setErrors(nextErrors);
    setServerError(null);
    setConflict(null);

    const firstBad = lines.findIndex((_, i) => nextErrors[`lines[${i}].sku`] || nextErrors[`lines[${i}].qty`]);
    if (firstBad >= 0) {
      const line = lines[firstBad];
      if (line) focusLine(line.key, nextErrors[`lines[${firstBad}].sku`] ? 'sku' : 'qty');
      return;
    }
    if (Object.keys(nextErrors).length > 0) return;

    create.mutate(
      {
        customer: customer.trim(),
        items: lines.map((l) => ({ sku: l.product?.sku ?? '', qty: Number(l.qty) })),
      },
      {
        onSuccess: (order) => onCreated(order),
        onError: (err) => {
          if (err instanceof ApiError && err.code === 'INSUFFICIENT_STOCK') {
            const sku = String(err.extra.sku ?? '');
            const line = lines.find((l) => l.product?.sku === sku);
            if (!line || !line.product) {
              setServerError(describeError(err));
              return;
            }
            pendingFocus.current = { key: line.key, part: 'qty' };
            setConflict({ key: line.key, message: describeError(err) });
            // Stock changed under us. Refresh this product so the indicator is current.
            void qc.invalidateQueries({ queryKey: queryKeys.productStock(line.product.id) });
            return;
          }
          if (err instanceof ApiError && err.code === 'VALIDATION_FAILED') {
            setErrors(mapServerFields(err.fields));
            return;
          }
          setServerError(describeError(err));
        },
      },
    );
  }

  const estimate = lines.reduce((sum, l) => {
    const qty = Number(l.qty);
    return l.product && isPositiveInteger(l.qty) ? sum + l.product.price * qty : sum;
  }, 0);

  const conflictLine = conflict ? lines.find((l) => l.key === conflict.key) : undefined;

  return (
    <>
      <Sheet
        titleId={titleId}
        title="New order"
        onRequestClose={requestClose}
        footer={
          <div className="form__footer">
            <p className="muted">
              Estimated total: <strong>{formatIDR(estimate)}</strong>. The server calculates the final total.
            </p>
            <div className="dialog__actions">
              <Button onClick={requestClose} disabled={saving}>
                Cancel
              </Button>
              <Button type="submit" form={formId} variant="primary" disabled={saving}>
                {saving ? 'Placing order…' : 'Place order'}
              </Button>
            </div>
          </div>
        }
      >
        <form id={formId} className="form" onSubmit={handleSubmit} noValidate>
          <div className="field">
            <label className="field__label" htmlFor={`${formId}-customer`}>
              Customer name
            </label>
            <input
              id={`${formId}-customer`}
              className="input"
              value={customer}
              disabled={saving}
              aria-invalid={Boolean(errors.customer) || undefined}
              aria-describedby={errors.customer ? `${formId}-customer-err` : undefined}
              onChange={(e) => setCustomer(e.target.value)}
            />
            <FieldError id={`${formId}-customer-err`} message={errors.customer} />
          </div>

          <fieldset className="field" disabled={saving}>
            <legend className="field__label">Items</legend>
            <ul className="lines">
              {lines.map((line, i) => (
                <OrderLineRow
                  key={line.key}
                  index={i}
                  line={line}
                  takenIds={takenIdsFor(line.key)}
                  errors={{ sku: errors[`lines[${i}].sku`], qty: errors[`lines[${i}].qty`] }}
                  conflict={conflict?.key === line.key ? conflict.message : undefined}
                  disabled={saving}
                  canRemove={lines.length > 1}
                  onSelect={(product) => updateLine(line.key, { product })}
                  onQtyChange={(qty) => updateLine(line.key, { qty })}
                  onRemove={() => removeLine(line.key)}
                  registerSku={(el) => registerRef(line.key, 'sku', el)}
                  registerQty={(el) => registerRef(line.key, 'qty', el)}
                />
              ))}
            </ul>
            <FieldError id={`${formId}-lines-err`} message={errors.lines} />
            <div>
              <Button onClick={addLine} disabled={lines.length >= MAX_ORDER_ITEMS}>
                + Add item
              </Button>
              {lines.length >= MAX_ORDER_ITEMS && (
                <p className="field__hint">An order can have at most {MAX_ORDER_ITEMS} items.</p>
              )}
            </div>
          </fieldset>

          {conflict && conflictLine && (
            <div className="banner banner--error" role="alert">
              <p>{conflict.message}</p>
              <p className="banner__detail">Reduce the quantity and try again.</p>
            </div>
          )}
          {serverError && (
            <div className="banner banner--error" role="alert">
              <p>{serverError}</p>
            </div>
          )}
        </form>
      </Sheet>

      {discardOpen && (
        <ConfirmDialog
          titleId={`${titleId}-discard`}
          title="Discard this order?"
          body="Your items will be lost."
          cancelLabel="Keep editing"
          confirmLabel="Discard"
          danger
          onCancel={() => setDiscardOpen(false)}
          onConfirm={onClose}
        />
      )}
    </>
  );
}

/** Maps server field keys (e.g. "items[1].qty") onto this form's keys. */
function mapServerFields(fields: Readonly<Record<string, readonly string[]>>): FieldErrors {
  const out: FieldErrors = {};
  for (const [key, messages] of Object.entries(fields)) {
    const first = messages[0];
    if (first === undefined) continue;
    out[key.replace(/^items\[(\d+)\]/, 'lines[$1]').replace(/^items$/, 'lines')] = first;
  }
  return out;
}
