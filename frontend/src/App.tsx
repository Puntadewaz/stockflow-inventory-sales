import { useState } from 'react';
import { OrdersPage } from './features/orders/OrdersPage';
import { ProductsPage } from './features/products/ProductsPage';

type Section = 'products' | 'orders';

const SECTIONS: { value: Section; label: string }[] = [
  { value: 'products', label: 'Products' },
  { value: 'orders', label: 'Orders' },
];

/**
 * Two sections don't justify a router dependency. Orders create and detail views
 * open as sheets on the same page, so there is no separate "new order" screen.
 */
export default function App() {
  const [section, setSection] = useState<Section>('products');

  return (
    <div className="shell">
      <a className="skip-link" href="#main">
        Skip to content
      </a>
      {/* Header and main share the .container class so their edges line up. */}
      <header className="topbar">
        <div className="container topbar__inner">
          <span className="brand">StockFlow</span>
          <nav aria-label="Main" className="nav">
            {SECTIONS.map((s) => (
              <button
                key={s.value}
                type="button"
                className="nav-link"
                aria-current={section === s.value ? 'page' : undefined}
                onClick={() => setSection(s.value)}
              >
                {s.label}
              </button>
            ))}
          </nav>
        </div>
      </header>

      <main id="main" tabIndex={-1} className="container">
        {section === 'products' && <ProductsPage />}
        {section === 'orders' && <OrdersPage />}
      </main>
    </div>
  );
}
