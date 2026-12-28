-- Demo catalogue: 12 products. Prices are IDR integers.
-- Stock values intentionally include low-stock (<= 10), out-of-stock, and one inactive product.
INSERT INTO products (sku, name, price, stock, is_active) VALUES
    ('KOPI-ARB-1KG',   'Kopi Arabika Gayo 1kg',         185000, 40,  TRUE),
    ('KOPI-ROB-500G',  'Kopi Robusta Lampung 500g',      62000,  8,  TRUE),
    ('TEH-MEL-100G',   'Teh Hijau Melati 100g',          27500, 120, TRUE),
    ('GULA-PAS-1KG',   'Gula Pasir Premium 1kg',         16500, 200, TRUE),
    ('SUSU-UHT-1L',    'Susu UHT Full Cream 1L',         21000,  0,  TRUE),
    ('MIE-GRG-DUS40',  'Mie Instan Goreng (dus 40)',    118000, 15,  TRUE),
    ('MINYAK-2L',      'Minyak Goreng 2L',               36000,  9,  TRUE),
    ('BERAS-PRM-5KG',  'Beras Premium 5kg',              82000, 60,  TRUE),
    ('SABUN-CAIR-900', 'Sabun Cair 900ml',               24500,  3,  TRUE),
    ('SAUS-SMB-340G',  'Saus Sambal 340g',               14000, 30,  FALSE),
    ('KECAP-MNS-600',  'Kecap Manis 600ml',              19500, 48,  TRUE),
    ('COKLAT-BUB-250', 'Serbuk Cokelat 250g',            44000, 22,  TRUE);

-- Every unit of opening stock gets an `in` movement, so history matches stock.
INSERT INTO stock_movements (product_id, type, qty, note)
SELECT id, 'in', stock, 'initial stock' FROM products WHERE stock > 0;
