import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, ApiError } from './client';
import { describeError } from '../lib/errors';

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  });
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('api client error handling', () => {
  it('maps the 409 INSUFFICIENT_STOCK envelope to sku and available', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(409, {
          error: { code: 'INSUFFICIENT_STOCK', message: 'x', sku: 'KOPI', available: 3, requestId: 'r1' },
        }),
      ),
    );

    const err = await api.createOrder({ customer: 'A', items: [{ sku: 'KOPI', qty: 9 }] }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    const apiErr = err as ApiError;
    expect(apiErr.status).toBe(409);
    expect(apiErr.code).toBe('INSUFFICIENT_STOCK');
    expect(apiErr.extra).toEqual({ sku: 'KOPI', available: 3 });
    expect(apiErr.requestId).toBe('r1');
    expect(describeError(apiErr)).toBe('Not enough stock for KOPI. Only 3 available.');
  });

  it('maps 400 VALIDATION_FAILED field messages', async () => {
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        jsonResponse(400, { error: { code: 'VALIDATION_FAILED', message: 'bad', fields: { 'items[0].qty': ['must be positive'] } } }),
      ),
    );
    const err = (await api.createOrder({ customer: 'A', items: [] }).catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe('VALIDATION_FAILED');
    expect(err.fields['items[0].qty']).toEqual(['must be positive']);
  });

  it('turns a non-JSON 500 into a generic error without leaking the body', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('<html>stack trace</html>', { status: 500 })));
    const err = (await api.getSummary().catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe('UNKNOWN_ERROR');
    expect(err.message).not.toContain('stack');
  });

  it('reports network failures as NETWORK_ERROR', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('fetch failed')));
    const err = (await api.getSummary().catch((e: unknown) => e)) as ApiError;
    expect(err.code).toBe('NETWORK_ERROR');
    expect(describeError(err)).toMatch(/Can't reach the server/);
  });
});
