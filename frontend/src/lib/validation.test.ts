import { describe, expect, it } from 'vitest';
import { validateAdjust, validateOrder } from './validation';

describe('validateAdjust', () => {
  it('accepts a positive whole quantity', () => {
    expect(validateAdjust({ qty: '3', note: '' })).toEqual({});
  });

  it('rejects zero, decimals, negatives, and text', () => {
    for (const qty of ['0', '1.5', '-2', 'abc', '']) {
      expect(validateAdjust({ qty, note: '' }).qty).toBeDefined();
    }
  });

  it('rejects notes over 200 characters', () => {
    expect(validateAdjust({ qty: '1', note: 'x'.repeat(201) }).note).toBeDefined();
  });
});

describe('validateOrder', () => {
  const ok = { customer: 'Toko A', lines: [{ sku: 'KOPI', qty: '2' }] };

  it('accepts a valid order', () => {
    expect(validateOrder(ok)).toEqual({});
  });

  it('requires a customer and at least one item', () => {
    expect(validateOrder({ customer: '  ', lines: [{ sku: 'KOPI', qty: '1' }] }).customer).toBeDefined();
    expect(validateOrder({ customer: 'A', lines: [] }).lines).toBeDefined();
  });

  it('flags missing product, duplicate product, and bad quantity per line', () => {
    const errors = validateOrder({
      customer: 'A',
      lines: [
        { sku: '', qty: '1' },
        { sku: 'KOPI', qty: '1' },
        { sku: 'KOPI', qty: '0' },
      ],
    });
    expect(errors['lines[0].sku']).toBeDefined();
    expect(errors['lines[2].sku']).toBeDefined();
    expect(errors['lines[2].qty']).toBeDefined();
    expect(errors['lines[1].qty']).toBeUndefined();
  });
});
