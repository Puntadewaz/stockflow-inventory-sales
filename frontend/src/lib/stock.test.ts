import { describe, expect, it } from 'vitest';
import { stockMeter, stockStatus } from './stock';

const base = { selected: true, loading: false, error: false };

describe('stockStatus', () => {
  it('shows nothing until a product is selected', () => {
    expect(stockStatus({ ...base, selected: false, stock: 5, qty: 1 })).toBeNull();
  });

  it('is OK when quantity fits and plenty remains', () => {
    expect(stockStatus({ ...base, stock: 50, qty: 2 })).toMatchObject({
      text: 'Stock 50 · OK',
      tone: 'success',
      blocking: false,
    });
  });

  it('warns when the order leaves 10 or fewer units', () => {
    expect(stockStatus({ ...base, stock: 12, qty: 9 })).toMatchObject({
      text: 'Stock 12 · Low after this order (3 left)',
      tone: 'warning',
      blocking: false,
    });
  });

  it('blocks when quantity exceeds stock and tells the user the maximum', () => {
    expect(stockStatus({ ...base, stock: 5, qty: 8 })).toMatchObject({
      text: 'Only 5 in stock. Reduce quantity to 5.',
      tone: 'danger',
      blocking: true,
    });
  });

  it('treats quantity equal to stock as allowed', () => {
    expect(stockStatus({ ...base, stock: 5, qty: 5 })?.blocking).toBe(false);
  });

  it('reports out of stock as blocking even before a quantity is entered', () => {
    expect(stockStatus({ ...base, stock: 0, qty: null })).toMatchObject({
      text: 'Out of stock',
      blocking: true,
    });
  });

  it('shows checking while the first request is pending', () => {
    expect(stockStatus({ ...base, loading: true, stock: undefined, qty: 1 })?.text).toBe('Checking stock…');
  });

  it('says verification happens on submit when the check fails', () => {
    expect(stockStatus({ ...base, error: true, stock: undefined, qty: 1 })).toMatchObject({
      text: "Couldn't check stock. It will be verified on submit.",
      blocking: false,
    });
  });

  it('keeps the last known stock when a later refresh fails', () => {
    expect(stockStatus({ ...base, error: true, stock: 20, qty: 2 })?.text).toBe('Stock 20 · OK');
  });
});

describe('stockMeter', () => {
  it('labels stock with text, not only color', () => {
    expect(stockMeter(0)).toMatchObject({ tone: 'out', label: 'Out of stock', ratio: 0 });
    expect(stockMeter(3)).toMatchObject({ tone: 'low', label: '3 low' });
    expect(stockMeter(12)).toMatchObject({ tone: 'ok', label: '12 in stock' });
  });

  it('keeps the bar fill between 0 and 1', () => {
    for (const stock of [0, 1, 10, 30, 500]) {
      const { ratio } = stockMeter(stock);
      expect(ratio).toBeGreaterThanOrEqual(0);
      expect(ratio).toBeLessThanOrEqual(1);
    }
  });
});
