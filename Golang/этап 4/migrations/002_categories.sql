CREATE TABLE IF NOT EXISTS categories (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    name TEXT NOT NULL UNIQUE
);

INSERT OR IGNORE INTO categories (name) VALUES
    ('Еда'),
    ('Транспорт'),
    ('Жильё'),
    ('Развлечения'),
    ('Покупки'),
    ('Здоровье'),
    ('Прочее');

ALTER TABLE expenses
    ADD COLUMN category_id INTEGER REFERENCES categories(id);

UPDATE expenses
SET category_id = (SELECT id FROM categories WHERE name = 'Прочее')
WHERE category_id IS NULL;

UPDATE expenses
SET date = substr(CAST(date AS TEXT), 1, 10)
WHERE length(CAST(date AS TEXT)) > 10;
