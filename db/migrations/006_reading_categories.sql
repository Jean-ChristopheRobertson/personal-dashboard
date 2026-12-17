INSERT INTO reading_categories (name, display_order)
SELECT category.name, category.display_order
FROM (VALUES
    ('Science', 1),
    ('Technology', 2),
    ('Philosophy', 3),
    ('History', 4),
    ('Economics', 5),
    ('Fiction', 6),
    ('Biography', 7),
    ('Politics', 8)
) AS category(name, display_order)
WHERE NOT EXISTS (
    SELECT 1 FROM reading_categories existing
    WHERE lower(existing.name) = lower(category.name)
);
