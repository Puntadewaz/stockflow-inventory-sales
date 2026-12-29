import { useEffect, useRef, type ButtonHTMLAttributes, type ReactNode, type Ref } from 'react';
import { stockMeter } from '../lib/stock';

type ButtonVariant = 'primary' | 'secondary' | 'danger' | 'ghost';

// React 19 passes ref as a normal prop, so Button forwards it without forwardRef.
export function Button({
  variant = 'secondary',
  className,
  type = 'button',
  ...rest
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: ButtonVariant; ref?: Ref<HTMLButtonElement> }) {
  return <button type={type} className={`btn btn--${variant} ${className ?? ''}`.trim()} {...rest} />;
}

export type BadgeTone = 'success' | 'muted' | 'warning' | 'danger';

/** Shows text next to the status. `icon` is decorative and is not the only cue. */
export function StatusBadge({ tone, icon, children }: { tone: BadgeTone; icon?: string; children: ReactNode }) {
  return (
    <span className={`badge badge--${tone}`}>
      {icon && <span aria-hidden="true" className="badge__icon">{icon}</span>}
      {children}
    </span>
  );
}

/**
 * 4px stock bar. The label is in aria-label, and low/out also get visible text so
 * the meaning does not depend on color.
 */
export function StockMeter({ stock }: { stock: number }) {
  const { ratio, tone, label } = stockMeter(stock);
  const text = tone === 'out' ? 'Out' : tone === 'low' ? 'Low' : '';
  // The text slot stays in the DOM even when empty (in stock), so bars line up across rows.
  return (
    <span className="meter" role="img" aria-label={label}>
      <span className={`meter__text meter__text--${tone}`} aria-hidden="true">{text}</span>
      <span className="meter__track" aria-hidden="true">
        <span className={`meter__fill meter__fill--${tone}`} style={{ width: `${Math.round(ratio * 100)}%` }} />
      </span>
    </span>
  );
}

export function Skeleton({ width = '100%', height = '1em' }: { width?: string; height?: string }) {
  return <span className="skeleton" style={{ width, height }} aria-hidden="true" />;
}

export function ErrorState({ message, onRetry }: { message: string; onRetry?: () => void }) {
  return (
    <div className="state state--error" role="alert">
      <p>{message}</p>
      {onRetry && <Button onClick={onRetry}>Try again</Button>}
    </div>
  );
}

export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="state" role="status">
      <p className="state__title">{title}</p>
      {children}
    </div>
  );
}

export function FieldError({ id, message }: { id: string; message: string | undefined }) {
  if (!message) return null;
  return (
    <p id={id} className="field-error">
      {message}
    </p>
  );
}

/**
 * Mount means open. Showing the dialog on mount and closing it on unmount keeps
 * the native focus trap, Escape, and focus return without extra open/close state.
 * Escape is routed to onRequestClose so the parent can ask before discarding work.
 */
export function Sheet({
  titleId,
  title,
  onRequestClose,
  children,
  footer,
}: {
  titleId: string;
  title: ReactNode;
  onRequestClose: () => void;
  children: ReactNode;
  footer?: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleRef = useRef<HTMLHeadingElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    dialog.showModal();
    titleRef.current?.focus();
    return () => {
      if (dialog.open) dialog.close();
    };
  }, []);

  return (
    <dialog
      ref={ref}
      className="sheet"
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        onRequestClose();
      }}
      onClick={(e) => {
        // A click on the dialog element itself (not its content) is a backdrop click.
        if (e.target === e.currentTarget) onRequestClose();
      }}
    >
      <div className="sheet__inner">
        <header className="sheet__header">
          <h2 id={titleId} ref={titleRef} tabIndex={-1} className="sheet__title">
            {title}
          </h2>
          <Button variant="ghost" onClick={onRequestClose} aria-label="Close">
            ×
          </Button>
        </header>
        <div className="sheet__body">{children}</div>
        {footer && <footer className="sheet__footer">{footer}</footer>}
      </div>
    </dialog>
  );
}

/** Small confirmation dialog. Mount means open; the safe action gets initial focus. */
export function ConfirmDialog({
  titleId,
  title,
  body,
  cancelLabel,
  confirmLabel,
  busyLabel,
  busy = false,
  danger = false,
  onCancel,
  onConfirm,
}: {
  titleId: string;
  title: string;
  body: string;
  cancelLabel: string;
  confirmLabel: string;
  busyLabel?: string;
  busy?: boolean;
  danger?: boolean;
  onCancel: () => void;
  onConfirm: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  const cancelRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    dialog.showModal();
    cancelRef.current?.focus();
    return () => {
      if (dialog.open) dialog.close();
    };
  }, []);

  return (
    <dialog
      ref={ref}
      className="dialog"
      aria-labelledby={titleId}
      onCancel={(e) => {
        e.preventDefault();
        if (!busy) onCancel();
      }}
    >
      <div className="dialog__body">
        <h2 id={titleId} className="dialog__title">
          {title}
        </h2>
        <p>{body}</p>
        <div className="dialog__actions">
          <Button ref={cancelRef} onClick={onCancel} disabled={busy}>
            {cancelLabel}
          </Button>
          <Button variant={danger ? 'danger' : 'primary'} onClick={onConfirm} disabled={busy}>
            {busy && busyLabel ? busyLabel : confirmLabel}
          </Button>
        </div>
      </div>
    </dialog>
  );
}
