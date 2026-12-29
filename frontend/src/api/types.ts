// Types for API responses. Keep them in sync with the backend
// (snake_case JSON). Each field here comes from a Go handler.

export interface Product {
  id: number;
  sku: string;
  name: string;
  price: number;
  stock: number;
  is_active: boolean;
  last_movement_at: string | null;
  created_at: string;
}

export interface Summary {
  total_products: number;
  active_products: number;
  total_stock_value: number;
  low_stock_count: number;
  low_stock_limit: number;
}

export interface Movement {
  id: number;
  product_id: number;
  type: 'in' | 'out';
  qty: number;
  note: string | null;
  created_at: string;
}

export type OrderStatus = 'CREATED' | 'CANCELLED';

export interface OrderItem {
  sku: string;
  name: string;
  qty: number;
  unit_price: number;
  line_total: number;
}

export interface Order {
  id: number;
  customer: string;
  status: OrderStatus;
  total: number;
  created_at: string;
  cancelled_at: string | null;
  items: OrderItem[];
}

/** One row of GET /api/orders. Line items come from GET /api/orders/:id. */
export interface OrderSummary {
  id: number;
  customer: string;
  status: OrderStatus;
  total: number;
  item_count: number;
  created_at: string;
  cancelled_at: string | null;
}

export interface OrderListParams {
  status?: OrderStatus;
  page?: number;
  limit?: number;
}

export interface ListResponse<T> {
  data: T[];
  page: number;
  limit: number;
  total: number;
}

export type ProductStatusFilter = 'all' | 'active' | 'inactive' | 'low_stock';

export interface ProductListParams {
  search?: string;
  status?: ProductStatusFilter;
  page?: number;
  limit?: number;
  sort?: 'sku' | 'name' | 'price' | 'stock' | 'created_at';
  order?: 'asc' | 'desc';
}

export interface AdjustStockBody {
  type: 'in' | 'out';
  qty: number;
  note: string;
}

export interface CreateOrderBody {
  customer: string;
  items: { sku: string; qty: number }[];
}
