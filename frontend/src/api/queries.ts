// Server state lives in TanStack Query. Mutations invalidate by prefix so every
// list, summary, and detail that depends on stock refetches after a change.
import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { api } from './client';
import type { AdjustStockBody, CreateOrderBody, ProductListParams } from './types';

export const queryKeys = {
  products: ['products'] as const,
  productList: (params: ProductListParams) => ['products', 'list', params] as const,
  summary: ['products', 'summary'] as const,
  order: (id: number) => ['orders', id] as const,
};

export function useProducts(params: ProductListParams) {
  return useQuery({
    queryKey: queryKeys.productList(params),
    queryFn: () => api.listProducts(params),
    placeholderData: keepPreviousData,
  });
}

export function useSummary() {
  return useQuery({ queryKey: queryKeys.summary, queryFn: api.getSummary });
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
    onSettled: () => qc.invalidateQueries({ queryKey: queryKeys.products }),
  });
}

export function useCancelOrder(id: number) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: () => api.cancelOrder(id),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: queryKeys.order(id) });
      void qc.invalidateQueries({ queryKey: queryKeys.products });
    },
  });
}
