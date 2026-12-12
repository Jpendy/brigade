-- Demo data for local dev: `task seed`. Fixed IDs and ON CONFLICT DO NOTHING, so it can run again safely.
-- An integration test loads this file, so it can't drift from the schema unnoticed.
INSERT INTO catalog.restaurants (id, name) VALUES
    ('01938a10-0000-7000-8000-000000000001', 'Brigade Burger'),
    ('01938a10-0000-7000-8000-000000000002', 'Mise Noodle Bar'),
    ('01938a10-0000-7000-8000-000000000003', 'Expo Tacos')
ON CONFLICT (id) DO NOTHING;

INSERT INTO catalog.menu_items (id, restaurant_id, name, description, price_cents, available) VALUES
    ('01938a10-0000-7000-8000-000000000101', '01938a10-0000-7000-8000-000000000001', 'Classic Burger', 'Beef patty, cheddar, pickles', 1150, true),
    ('01938a10-0000-7000-8000-000000000102', '01938a10-0000-7000-8000-000000000001', 'Fries', 'Hand-cut, sea salt', 450, true),
    ('01938a10-0000-7000-8000-000000000103', '01938a10-0000-7000-8000-000000000001', 'Truffle Burger', 'Weekend special', 1650, false),
    ('01938a10-0000-7000-8000-000000000201', '01938a10-0000-7000-8000-000000000002', 'Tonkotsu Ramen', 'Pork broth, chashu, egg', 1500, true),
    ('01938a10-0000-7000-8000-000000000202', '01938a10-0000-7000-8000-000000000002', 'Gyoza', 'Six pieces', 700, true),
    ('01938a10-0000-7000-8000-000000000301', '01938a10-0000-7000-8000-000000000003', 'Al Pastor Taco', 'Pork, pineapple, cilantro', 400, true)
ON CONFLICT (id) DO NOTHING;
