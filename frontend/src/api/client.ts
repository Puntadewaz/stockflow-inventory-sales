// The only module that calls fetch. Components don't build URLs or parse
// error bodies themselves.
import type {
  AdjustStockBody,
  CreateOrderBody,
  ListResponse,
  Movement,
  Order,
  OrderListParams,
  OrderSummary,
  Product,
  ProductListParams,
  Summary,
} from './types';

/** Error thrown for every non-2xx response and for network failures. */
export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly fields: Readonly<Record<string, readonly string[]>>;
  readonly extra: Readonly<Record<string, unknown>>;
  readonly requestId: string | undefined;

  constructor(init: {
    status: number;
    code: string;
    message: string;
    fields?: Record<string, string[]>;
    extra?: Record<string, unknown>;
    requestId?: string;
  }) {
    super(init.message);
    this.name = 'ApiError';
    this.status = init.status;
    this.code = init.code;
    this.fields = init.fields ?? {};
    this.extra = init.extra ?? {};
    this.requestId = init.requestId;
  }
}

type ErrorEnvelope = {
  error?: {
    code?: unknown;
    message?: unknown;
    fields?: unknown;
    requestId?: unknown;
  } & Record<string, unknown>;
};

const BASE = '/api';

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(`${BASE}${path}`, {
      ...init,
      headers: {
        Accept: 'application/json',
        ...(init?.body ? { 'Content-Type': 'application/json' } : {}),
        ...init?.headers,
      },
    });
  } catch {
    throw new ApiError({ status: 0, code: 'NETWORK_ERROR', message: 'Network error' });
  }

  if (res.status === 204) {
    return undefined as T;
  }

  const body: unknown = await res.json().catch(() => null);
  if (!res.ok) {
    throw toApiError(res.status, body);
  }
  return body as T;
}

function toApiError(status: number, body: unknown): ApiError {
  const err = (body as ErrorEnvelope | null)?.error;
  if (!err || typeof err.code !== 'string') {
    return new ApiError({ status, code: 'UNKNOWN_ERROR', message: `Request failed (${status})` });
  }
  const { code, message, fields, requestId, ...extra } = err;
  return new ApiError({
    status,
    code,
    message: typeof message === 'string' ? message : 'Request failed',
    fields: isFieldMap(fields) ? fields : undefined,
    extra,
    requestId: typeof requestId === 'string' ? requestId : undefined,
  });
}

function isFieldMap(v: unknown): v is Record<string, string[]> {
  return typeof v === 'object' && v !== null && !Array.isArray(v);
}

function query(params: Record<string, string | number | undefined>): string {
  const sp = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== '') sp.set(k, String(v));
  }
  const s = sp.toString();
  return s ? `?${s}` : '';
}

const json = (body: unknown): RequestInit => ({ method: 'POST', body: JSON.stringify(body) });

export const api = {
  listProducts(params: ProductListParams): Promise<ListResponse<Product>> {
    return request<ListResponse<Product>>(`/products${query({ ...params })}`);
  },

  /** Current product state, including live stock. Used for the inline stock check. */
  async getProduct(id: number): Promise<Product> {
    return (await request<{ data: Product }>(`/products/${id}`)).data;
  },

  async getSummary(): Promise<Summary> {
    return (await request<{ data: Summary }>('/products/summary')).data;
  },

  async adjustStock(productId: number, body: AdjustStockBody): Promise<Product> {
    return (await request<{ data: Product }>(`/products/${productId}/stock`, json(body))).data;
  },

  listMovements(productId: number, page = 1): Promise<ListResponse<Movement>> {
    return request<ListResponse<Movement>>(`/products/${productId}/movements${query({ page })}`);
  },

  listOrders(params: OrderListParams): Promise<ListResponse<OrderSummary>> {
    return request<ListResponse<OrderSummary>>(`/orders${query({ ...params })}`);
  },

  async createOrder(body: CreateOrderBody): Promise<Order> {
    return (await request<{ data: Order }>('/orders', json(body))).data;
  },

  async getOrder(id: number): Promise<Order> {
    return (await request<{ data: Order }>(`/orders/${id}`)).data;
  },

  async cancelOrder(id: number): Promise<Order> {
    return (await request<{ data: Order }>(`/orders/${id}/cancel`, { method: 'POST' })).data;
  },
};
