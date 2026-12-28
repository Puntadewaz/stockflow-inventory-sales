import { useState } from 'react';
import { CreateOrderPage } from './features/orders/CreateOrderPage';
import { OrderDetailPage } from './features/orders/OrderDetailPage';
import { ProductsPage } from './features/products/ProductsPage';

type View = { name: 'products' } | { name: 'new-order' } | { name: 'order'; id: number };

/**
 * Three screens don't justify a router dependency. State-based views keep the
 * bundle small; deep links to orders are a known limitation (see README).
 */
export default function App() {
  const [view, setView] = useState<View>({ name: 'products' });
  const navActive = view.name === 'new-order' ? 'new-order' : 'products';

  return (
    <div className="shell">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      <header className="topbar">
        <div className="topbar__inner">
          <span className="brand">StockFlow</span>
          <nav aria-label="Main">
            <button
              type="button"
              className="nav-link"
              aria-current={navActive === 'products' ? 'page' : undefined}
              onClick={() => setView({ name: 'products' })}
            >
              Products
            </button>
            <button
              type="button"
              className="nav-link"
              aria-current={navActive === 'new-order' ? 'page' : undefined}
              onClick={() => setView({ name: 'new-order' })}
            >
              New order
            </button>
          </nav>
        </div>
      </header>

      <main id="main" tabIndex={-1}>
        {view.name === 'products' && <ProductsPage />}
        {view.name === 'new-order' && (
          <CreateOrderPage
            onCancel={() => setView({ name: 'products' })}
            onCreated={(id) => setView({ name: 'order', id })}
          />
        )}
        {view.name === 'order' && (
          <OrderDetailPage orderId={view.id} onBack={() => setView({ name: 'products' })} />
        )}
      </main>
    </div>
  );
}
