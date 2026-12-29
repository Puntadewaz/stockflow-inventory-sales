// Server state lives in TanStack Query. Mutations invalidate by prefix so every
// list, summary, and detail that depends on stock refetches after a change.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from './client';
import type {
  AdjustStockBody,
  CreateOrderBody,
  OrderListParams,
  ProductListParams,
} from './types';

export const queryKeys = {
  products: ['products'] as const,
  productList: (params: ProductListParams) => ['products', 'list', params] as const,
  productStock: (id: number) => ['products', 'stock', id] as const,
  summary: ['products', 'summary'] as const,
  orders: ['orders'] as const,
  orderList: (params: OrderListParams) => ['orders', 'list', params] as const,
  order: (id: number) => ['orders', id] as const,
};

export function useProducts(params: ProductListParams) {
  return useQuery({
    queryKey: queryKeys.productList(params),
    queryFn: () => api.listProducts(params),
    placeholderData: keepPreviousData,
  });
}

const PRODUCT_STOCK_STALE_MS = 30_000;

/**
 * Stock for one product. A new product id is a new key, so picking a product
 * fetches once; within 30s the cache is reused. No refetch on window focus and
 * none on quantity change: checking qty against this value is local. The 409 on
 * submit stays the authority; this only drives the indicator and the pre-submit check.
 */
export function useProductStock(productId: number | null) {
  return useQuery({
    queryKey: queryKeys.productStock(productId ?? -1),
    queryFn: () => api.getProduct(productId ?? -1),
    enabled: productId !== null,
    staleTime: PRODUCT_STOCK_STALE_MS,
    refetchOnWindowFocus: false,
  });
}

export function useSummary() {
  return useQuery({ queryKey: queryKeys.summary, queryFn: api.getSummary });
}

export function useOrders(params: OrderListParams) {
  return useQuery({
    queryKey: queryKeys.orderList(params),
    queryFn: () => api.listOrders(params),
    placeholderData: keepPreviousData,
  });
}

export function useOrder(id: number) {
  return useQuery({ queryKey: queryKeys.order(id), queryFn: () => api.getOrder(id) });
}

export function useAdjustStock(productId: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: AdjustStockBody) => api.adjustStock(productId, body),
    onSettled: () => qc.invalidateQueries({ queryKey: queryKeys.products }),
  });
}

export function useCreateOrder() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateOrderBody) => api.createOrder(body),
    // Stock changed and a new order exists: refresh both lists and stock.
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.products });
      void qc.invalidateQueries({ queryKey: queryKeys.orders });
    },
  });
}

export function useCancelOrder(id: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.cancelOrder(id),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.order(id) });
      void qc.invalidateQueries({ queryKey: queryKeys.orders });
      void qc.invalidateQueries({ queryKey: queryKeys.products });
    },
  });
}
