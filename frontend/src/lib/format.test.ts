import { describe, expect, it } from 'vitest';
import { formatIDR, formatRelative } from './format';

describe('formatIDR', () => {
  it('uses dot thousands separators and no decimals', () => {
    const out = formatIDR(1234567);
    expect(out).toMatch(/1\.234\.567/);
    expect(out).not.toMatch(/,/);
    expect(out).not.toMatch(/\.\d{2}$/);
  });

  it('formats zero', () => {
    expect(formatIDR(0)).toMatch(/^Rp\s?0$/);
  });
});

describe('formatRelative', () => {
  const now = new Date('2026-12-28T12:00:00Z');

  it('returns Never for null', () => {
    expect(formatRelative(null, now)).toBe('Never');
  });

  it('shows just now under a minute', () => {
    expect(formatRelative('2026-12-28T11:59:30Z', now)).toBe('just now');
  });

  it('shows hours and days in short form', () => {
    expect(formatRelative('2026-12-28T10:00:00Z', now)).toBe('2h ago');
    expect(formatRelative('2026-12-26T12:00:00Z', now)).toBe('2d ago');
  });

  it('treats future timestamps (clock skew) as just now', () => {
    expect(formatRelative('2026-12-28T13:00:00Z', now)).toBe('just now');
  });
});
