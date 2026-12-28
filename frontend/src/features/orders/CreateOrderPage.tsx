import { useId, useState, type FormEvent } from 'react';
import { ApiError } from '../../api/client';
import { useCreateOrder, useProducts } from '../../api/queries';
import type { Product } from '../../api/types';
import { Button, EmptyState, ErrorState, FieldError, Skeleton } from '../../components/ui';
import { describeError } from '../../lib/errors';
import { formatIDR } from '../../lib/format';
import { validateOrder, type FieldErrors, type OrderLineInput } from '../../lib/validation';

interface Props {
  onCreated: (orderId: number) => void;
  onCancel: () => void;
}

const emptyLine = (): OrderLineInput => ({ sku: '', qty: '1' });

export function CreateOrderPage({ onCreated, onCancel }: Props) {
  const formId = useId();
  const [customer, setCustomer] = useState('');
  const [lines, setLines] = useState<OrderLineInput[]>([emptyLine()]);
  const [errors, setErrors] = useState<FieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  // SKU and message for a 409, rendered on the matching line.
  const [stockConflict, setStockConflict] = useState<{ sku: string; message: string } | null>(null);

  const catalogue = useProducts({ status: 'active', limit: 100, sort: 'sku', order: 'asc' });
  const create = useCreateOrder();
  const productBySku = new Map<string, Product>((catalogue.data?.data ?? []).map((p) => [p.sku, p]));

  function updateLine(index: number, patch: Partial<OrderLineInput>) {
    setLines((prev) => prev.map((l, i) => (i === index ? { ...l, ...patch } : l)));
  }

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const nextErrors = validateOrder({ customer, lines });
    setErrors(nextErrors);
    setServerError(null);
    setStockConflict(null);
    if (Object.keys(nextErrors).length > 0) return;

    create.mutate(
      {
        customer: customer.trim(),
        items: lines.map((l) => ({ sku: l.sku, qty: Number(l.qty) })),
      },
      {
        onSuccess: (order) => onCreated(order.id),
        onError: (err) => {
          if (err instanceof ApiError && err.code === 'INSUFFICIENT_STOCK') {
            const sku = String(err.extra.sku ?? '');
            setStockConflict({ sku, message: describeError(err) });
            // Stock changed under us: refresh the catalogue so the picker is current.
            void catalogue.refetch();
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
    const p = productBySku.get(l.sku);
    const qty = Number(l.qty);
    return p && Number.isInteger(qty) && qty > 0 ? sum + p.price * qty : sum;
  }, 0);

  const saving = create.isPending;

  return (
    <div className="page">
      <header className="page__header">
        <h1>New order</h1>
        <Button onClick={onCancel}>Back to products</Button>
      </header>

      {catalogue.isError && (
        <ErrorState message={describeError(catalogue.error)} onRetry={() => void catalogue.refetch()} />
      )}

      <form className="panel form" onSubmit={handleSubmit} noValidate>
        <div className="field">
          <label className="field__label" htmlFor={`${formId}-customer`}>
            Customer name
          </label>
          <input
            id={`${formId}-customer`}
            className="input"
            value={customer}
            disabled={saving}
            aria-invalid={Boolean(errors.customer)}
            aria-describedby={errors.customer ? `${formId}-customer-err` : undefined}
            onChange={(e) => setCustomer(e.target.value)}
          />
          <FieldError id={`${formId}-customer-err`} message={errors.customer} />
        </div>

        <fieldset className="field" disabled={saving}>
          <legend className="field__label">Items</legend>
          {catalogue.isPending && <Skeleton height="2.5em" />}
          {catalogue.data && catalogue.data.data.length === 0 && (
            <EmptyState title="No active products to order." />
          )}

          <ul className="lines">
            {lines.map((line, i) => {
              const product = productBySku.get(line.sku);
              const conflict = stockConflict && stockConflict.sku === line.sku ? stockConflict.message : undefined;
              const skuErr = errors[`lines[${i}].sku`];
              const qtyErr = errors[`lines[${i}].qty`];
              return (
                <li key={i} className={`line ${conflict ? 'line--conflict' : ''}`}>
                  <div className="field line__sku">
                    <label className="visually-hidden" htmlFor={`${formId}-sku-${i}`}>
                      Product for item {i + 1}
                    </label>
                    <select
                      id={`${formId}-sku-${i}`}
                      className="input"
                      value={line.sku}
                      aria-invalid={Boolean(skuErr || conflict)}
                      onChange={(e) => updateLine(i, { sku: e.target.value })}
                    >
                      <option value="">Choose a product…</option>
                      {(catalogue.data?.data ?? []).map((p) => (
                        <option key={p.id} value={p.sku}>
                          {p.sku} — {p.name}
                        </option>
                      ))}
                    </select>
                    <FieldError id={`${formId}-sku-err-${i}`} message={skuErr} />
                    {product && !conflict && (
                      <p className="field__hint">
                        {formatIDR(product.price)} · {product.stock} in stock
                      </p>
                    )}
                    {conflict && (
                      <p className="field-error" role="alert">
                        {conflict}
                      </p>
                    )}
                  </div>

                  <div className="field line__qty">
                    <label className="visually-hidden" htmlFor={`${formId}-qty-${i}`}>
                      Quantity for item {i + 1}
                    </label>
                    <input
                      id={`${formId}-qty-${i}`}
                      className="input"
                      inputMode="numeric"
                      value={line.qty}
                      aria-invalid={Boolean(qtyErr)}
                      onChange={(e) => updateLine(i, { qty: e.target.value })}
                    />
                    <FieldError id={`${formId}-qty-err-${i}`} message={qtyErr} />
                  </div>

                  <Button
                    variant="ghost"
                    onClick={() => setLines((prev) => prev.filter((_, idx) => idx !== i))}
                    disabled={lines.length === 1}
                    aria-label={`Remove item ${i + 1}`}
                  >
                    Remove
                  </Button>
                </li>
              );
            })}
          </ul>
          <FieldError id={`${formId}-lines-err`} message={errors.lines} />

          <Button
            onClick={() => setLines((prev) => [...prev, emptyLine()])}
            disabled={lines.length >= 50 || catalogue.isPending}
          >
            Add item
          </Button>
        </fieldset>

        {serverError && (
          <div className="banner banner--error" role="alert">
            <p>{serverError}</p>
          </div>
        )}

        <div className="form__footer">
          <p className="muted">
            Estimated total: <strong>{formatIDR(estimate)}</strong>. The server calculates the final total.
          </p>
          <Button type="submit" variant="primary" disabled={saving || catalogue.isPending}>
            {saving ? 'Placing order…' : 'Place order'}
          </Button>
        </div>
      </form>
    </div>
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
