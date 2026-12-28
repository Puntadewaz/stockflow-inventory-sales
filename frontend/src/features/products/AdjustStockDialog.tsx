import { useEffect, useId, useRef, useState, type FormEvent } from 'react';
import { ApiError } from '../../api/client';
import { useAdjustStock } from '../../api/queries';
import type { Product } from '../../api/types';
import { describeError } from '../../lib/errors';
import { validateAdjust, type FieldErrors } from '../../lib/validation';
import { Button, FieldError } from '../../components/ui';

interface Props {
  product: Product | null;
  onClose: () => void;
}

/**
 * Native <dialog> gives focus trapping, Escape to close, and a backdrop for free.
 * Submit stays disabled while saving to prevent double adjustments.
 */
export function AdjustStockDialog({ product, onClose }: Props) {
  const ref = useRef<HTMLDialogElement>(null);
  const formId = useId();
  const [direction, setDirection] = useState<'in' | 'out'>('in');
  const [qty, setQty] = useState('');
  const [note, setNote] = useState('');
  const [fieldErrors, setFieldErrors] = useState<FieldErrors>({});
  const [serverError, setServerError] = useState<string | null>(null);
  const [available, setAvailable] = useState<number | null>(null);

  const mutation = useAdjustStock(product?.id ?? -1);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (product && !dialog.open) {
      setDirection('in');
      setQty('');
      setNote('');
      setFieldErrors({});
      setServerError(null);
      setAvailable(null);
      mutation.reset();
      dialog.showModal();
    } else if (!product && dialog.open) {
      dialog.close();
    }
  }, [product]);

  function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!product) return;
    const errors = validateAdjust({ qty, note });
    setFieldErrors(errors);
    setServerError(null);
    if (Object.keys(errors).length > 0) return;

    mutation.mutate(
      { type: direction, qty: Number(qty), note: note.trim() },
      {
        onSuccess: () => ref.current?.close(),
        onError: (err) => {
          setServerError(describeError(err));
          if (err instanceof ApiError && err.code === 'INSUFFICIENT_STOCK') {
            setAvailable(Number(err.extra.available ?? 0));
          }
        },
      },
    );
  }

  const isSaving = mutation.isPending;

  return (
    <dialog
      ref={ref}
      className="dialog"
      aria-labelledby={`${formId}-title`}
      onClose={onClose}
    >
      {product && (
        <form className="dialog__body" onSubmit={handleSubmit} noValidate>
          <h2 id={`${formId}-title`} className="dialog__title">
            Adjust stock
          </h2>
          <p className="dialog__meta">
            {product.name} <span className="mono">({product.sku})</span> · Current stock{' '}
            <strong>{product.stock}</strong>
          </p>

          <fieldset className="field" disabled={isSaving}>
            <legend className="field__label">Direction</legend>
            <div className="segmented" role="radiogroup">
              {(['in', 'out'] as const).map((d) => (
                <label key={d} className="segmented__option">
                  <input
                    type="radio"
                    name={`${formId}-direction`}
                    value={d}
                    checked={direction === d}
                    onChange={() => setDirection(d)}
                  />
                  <span>{d === 'in' ? 'Stock in' : 'Stock out'}</span>
                </label>
              ))}
            </div>
          </fieldset>

          <div className="field">
            <label className="field__label" htmlFor={`${formId}-qty`}>
              Quantity
            </label>
            <input
              id={`${formId}-qty`}
              className="input"
              inputMode="numeric"
              autoComplete="off"
              value={qty}
              disabled={isSaving}
              aria-invalid={Boolean(fieldErrors.qty)}
              aria-describedby={fieldErrors.qty ? `${formId}-qty-err` : undefined}
              onChange={(e) => setQty(e.target.value)}
              autoFocus
            />
            <FieldError id={`${formId}-qty-err`} message={fieldErrors.qty} />
          </div>

          <div className="field">
            <label className="field__label" htmlFor={`${formId}-note`}>
              Note <span className="field__hint">(optional)</span>
            </label>
            <input
              id={`${formId}-note`}
              className="input"
              value={note}
              disabled={isSaving}
              maxLength={400}
              aria-invalid={Boolean(fieldErrors.note)}
              onChange={(e) => setNote(e.target.value)}
            />
            <FieldError id={`${formId}-note-err`} message={fieldErrors.note} />
          </div>

          {serverError && (
            <div className="banner banner--error" role="alert">
              <p>{serverError}</p>
              {available !== null && (
                <p className="banner__detail">
                  Available now: <strong>{available}</strong>. Reduce the quantity and try again.
                </p>
              )}
            </div>
          )}

          <div className="dialog__actions">
            <Button onClick={() => ref.current?.close()} disabled={isSaving}>
              Cancel
            </Button>
            <Button type="submit" variant="primary" disabled={isSaving}>
              {isSaving ? 'Saving…' : 'Save adjustment'}
            </Button>
          </div>
        </form>
      )}
    </dialog>
  );
}
