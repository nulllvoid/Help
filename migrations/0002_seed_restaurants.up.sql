-- Example seed data for local development. Replace with real vetted
-- restaurant partners before any production use.

INSERT INTO restaurants (id, name, active) VALUES
    ('00000000-0000-0000-0000-000000000001', 'Restaurant A - Veg Biryani House', true),
    ('00000000-0000-0000-0000-000000000002', 'Restaurant B - Sandwich Stop', true)
ON CONFLICT DO NOTHING;

INSERT INTO menu_items (restaurant_id, name, price_inr) VALUES
    ('00000000-0000-0000-0000-000000000001', 'Veg Biryani', 120),
    ('00000000-0000-0000-0000-000000000001', 'Dal + Rice', 90),
    ('00000000-0000-0000-0000-000000000002', 'Veg Sandwich', 60),
    ('00000000-0000-0000-0000-000000000002', 'Grilled Cheese Sandwich', 70)
ON CONFLICT DO NOTHING;
