// Shared API contract types. Keep in sync with backend response shapes
// (snake_case JSON). Every field here is produced by the Go handlers.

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
