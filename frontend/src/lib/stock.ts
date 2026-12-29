// Pure stock rules for the UI. The server stays authoritative: these values only
// drive the inline indicator, and a 409 on submit is still shown as-is.
import { LOW_STOCK_LIMIT } from './validation';

export type StockTone = 'success' | 'warning' | 'danger' | 'muted';

export interface StockStatus {
  /** Text shown under the product picker. It is always set, so color is not the only cue. */
  text: string;
  tone: StockTone;
  /** Symbol shown next to the text; decorative, aria-hidden. */
  icon: string;
  /** True when the server will certainly reject this line (known stock is too low). */
  blocking: boolean;
}

export interface StockInput {
  /** Product selected. When false, nothing is shown. */
  selected: boolean;
  /** Stock from the server. undefined while the first request is in flight. */
  stock: number | undefined;
  loading: boolean;
  error: boolean;
  /** Parsed quantity, or null when the field is empty or not a positive integer. */
  qty: number | null;
}

/** Returns null when no product is selected (no indicator at all). */
export function stockStatus(input: StockInput): StockStatus | null {
  if (!input.selected) return null;
  if (input.error && input.stock === undefined) {
    return {
      text: "Couldn't check stock. It will be verified on submit.",
      tone: 'muted',
      icon: '!',
      blocking: false,
    };
  }
  if (input.stock === undefined || input.loading) {
    return { text: 'Checking stock…', tone: 'muted', icon: '⟳', blocking: false };
  }

  const stock = input.stock;
  if (stock === 0) {
    return { text: 'Out of stock', tone: 'danger', icon: '✕', blocking: true };
  }
  if (input.qty === null) {
    return { text: `Stock ${stock}`, tone: 'muted', icon: '', blocking: false };
  }
  if (input.qty > stock) {
    return {
      text: `Only ${stock} in stock. Reduce quantity to ${stock}.`,
      tone: 'danger',
      icon: '✕',
      blocking: true,
    };
  }
  const remaining = stock - input.qty;
  if (remaining <= LOW_STOCK_LIMIT) {
    return {
      text: `Stock ${stock} · Low after this order (${remaining} left)`,
      tone: 'warning',
      icon: '⚠',
      blocking: false,
    };
  }
  return { text: `Stock ${stock} · OK`, tone: 'success', icon: '✓', blocking: false };
}

export type MeterTone = 'ok' | 'low' | 'out';

export interface StockMeterView {
  /** 0..1 fill of the 4px bar. Scale is stable: stock / max(stock, 3 × limit). */
  ratio: number;
  tone: MeterTone;
  label: string;
}

export function stockMeter(stock: number): StockMeterView {
  const scale = Math.max(stock, LOW_STOCK_LIMIT * 3);
  const ratio = scale === 0 ? 0 : stock / scale;
  if (stock === 0) return { ratio, tone: 'out', label: 'Out of stock' };
  if (stock <= LOW_STOCK_LIMIT) return { ratio, tone: 'low', label: `${stock} low` };
  return { ratio, tone: 'ok', label: `${stock} in stock` };
}
