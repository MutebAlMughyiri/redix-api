-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- «المبيعات» is never revenue (the owner, 28 Dec 2026, redix-api #229 D1, D2): a third item built into every project, on the revenue side, whose
-- entries are sales, a kind of their own; and «تفعيل البيع», which shows «البيع والربح» on the summary and changes no figure (D4, G2: off).
INSERT INTO lk_entry_kind (id, name) VALUES (5, 'Sale');
ALTER TABLE projects ADD COLUMN sells INTEGER NOT NULL DEFAULT 0 CHECK (sells IN (0, 1));

-- items is made again with the third built-in in its CHECK, on the revenue side, as SQLite cannot change a CHECK in place. Its rows wait in a copy
-- while it is dropped, so every table pointing at items still points at it, and each row put back answers the references its drop left open.
PRAGMA defer_foreign_keys = ON;
CREATE TABLE items_copy (id TEXT NOT NULL, project_id TEXT NOT NULL, name TEXT NOT NULL, side INTEGER NOT NULL, sort_order INTEGER NOT NULL,
    is_active INTEGER NOT NULL, built_in INTEGER NOT NULL) STRICT;
INSERT INTO items_copy (id, project_id, name, side, sort_order, is_active, built_in)
SELECT id, project_id, name, side, sort_order, is_active, built_in FROM items;
DROP TABLE items;
CREATE TABLE items (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    side INTEGER NOT NULL,
    sort_order INTEGER NOT NULL,
    is_active INTEGER CHECK (is_active IN (0, 1)) NOT NULL,
    built_in INTEGER NOT NULL DEFAULT 0 CHECK (built_in IN (0, 1, 2, 3) AND (built_in IN (1, 2)) = (side = 2) AND (built_in <> 3 OR side = 1)),
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (side) REFERENCES lk_side (id)
) STRICT;
INSERT INTO items (id, project_id, name, side, sort_order, is_active, built_in)
SELECT id, project_id, name, side, sort_order, is_active, built_in FROM items_copy;
DROP TABLE items_copy;
CREATE INDEX ix_items_project_id ON items (project_id);
CREATE INDEX ix_items_side ON items (side);
CREATE UNIQUE INDEX ix_items_project_id_built_in ON items (project_id, built_in) WHERE built_in <> 0;

-- The words: the built-in item's name, the summary's new lines and the switch (#229, its words table); «الفائض» and «الربح» as the owner names them.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa001', 'items.sales', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa002', 'summary.netCost', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa003', 'summary.netCostHint', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa004', 'summary.salesAndProfit', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa005', 'summary.profitPercent', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa006', 'projects.sells', ''),
    ('0194f8b2-5d1e-7a20-9b31-6c7d8e9fa007', 'projects.sellsHint', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa001', (SELECT id FROM translation_keys WHERE key = 'items.sales'), 'ar', 'المبيعات'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa002', (SELECT id FROM translation_keys WHERE key = 'items.sales'), 'en', 'Sales'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa003', (SELECT id FROM translation_keys WHERE key = 'summary.netCost'), 'ar', 'صافي التكلفة'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa004', (SELECT id FROM translation_keys WHERE key = 'summary.netCost'), 'en', 'Net cost'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa005', (SELECT id FROM translation_keys WHERE key = 'summary.netCostHint'), 'ar', 'المصروفات − الإيرادات'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa006', (SELECT id FROM translation_keys WHERE key = 'summary.netCostHint'), 'en', 'Expenses − revenue'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa007', (SELECT id FROM translation_keys WHERE key = 'summary.salesAndProfit'), 'ar', 'البيع والربح'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa008', (SELECT id FROM translation_keys WHERE key = 'summary.salesAndProfit'), 'en', 'Sales and profit'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa009', (SELECT id FROM translation_keys WHERE key = 'summary.profitPercent'), 'ar', 'نسبة الربح من التكلفة'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa00a', (SELECT id FROM translation_keys WHERE key = 'summary.profitPercent'), 'en', 'Profit on cost'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa00b', (SELECT id FROM translation_keys WHERE key = 'projects.sells'), 'ar', 'تفعيل البيع'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa00c', (SELECT id FROM translation_keys WHERE key = 'projects.sells'), 'en', 'Show sales and profit'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa00d', (SELECT id FROM translation_keys WHERE key = 'projects.sellsHint'), 'ar', 'يُظهر «البيع والربح» في الملخص، ولا يغيّر أي رقم'),
    ('0194f8b2-5d1e-7a20-9b32-6c7d8e9fa00e', (SELECT id FROM translation_keys WHERE key = 'projects.sellsHint'), 'en', 'Shows Sales and profit on the summary; changes no figure');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'الفائض (المبلغ المفروض بالحساب)' ELSE 'Surplus (what the accounts should hold)' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'summary.surplus');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'الربح' ELSE 'Profit' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'summary.netProfit');

-- «حقوق الشركاء» is no longer shown anywhere: every word that said it says «رأس المال والتوزيعات» (the owner, 28 Dec 2026, Q3).
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'رأس المال والتوزيعات' ELSE 'Capital and distributions' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.sidePartnersEquity');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'رأس المال والتوزيعات للبندين المدمجين وحدهما.' ELSE 'Capital and distributions hold the two built-in items alone.' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.partnersEquitySide');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'تسجيل رأس المال والتوزيعات' ELSE 'Record capital and distributions' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.recordPartnersEquity');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'يرى رأس المال والتوزيعات' ELSE 'See capital and distributions' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'permissions.seePartnersEquity');
UPDATE translations SET value = CASE language WHEN 'ar' THEN 'رأس المال والتوزيعات بانتظار الاعتماد' ELSE 'Capital and distributions waiting for approval' END
WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.pendingPartnersEquity');

-- In each approved project, its active revenue item named «المبيعات», the first by its place, becomes the built-in, keeping its tables and entries
-- and leaving its category, which goes if it held nothing else (G11, G12); it stands after the side's last line.
CREATE TABLE marked_sales (item_id TEXT NOT NULL, category_id TEXT NOT NULL) STRICT;
INSERT INTO marked_sales (item_id, category_id)
SELECT items.id, COALESCE(item_categories.category_id, '') FROM items
    JOIN projects ON projects.id = items.project_id
    LEFT JOIN item_categories ON item_categories.item_id = items.id
WHERE projects.status IN (0, 1) AND items.side = 1 AND items.built_in = 0 AND items.is_active = 1
    AND items.name = (SELECT value FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
                      WHERE translation_keys.key = 'items.sales' AND translations.language = 'ar')
    AND NOT EXISTS (SELECT 1 FROM items earlier WHERE earlier.project_id = items.project_id AND earlier.side = 1 AND earlier.built_in = 0
                    AND earlier.is_active = 1 AND earlier.name = items.name AND (earlier.sort_order, earlier.id) < (items.sort_order, items.id));
DELETE FROM item_categories WHERE item_id IN (SELECT item_id FROM marked_sales);
DELETE FROM categories WHERE id IN (SELECT category_id FROM marked_sales)
    AND NOT EXISTS (SELECT 1 FROM item_categories WHERE item_categories.category_id = categories.id);
UPDATE items SET built_in = 3,
    sort_order = 1 + (SELECT MAX(place) FROM (SELECT categories.sort_order AS place FROM categories
                                              WHERE categories.project_id = items.project_id AND categories.side = 1
                                              UNION ALL
                                              SELECT alone.sort_order FROM items alone
                                              WHERE alone.project_id = items.project_id AND alone.side = 1
                                                  AND NOT EXISTS (SELECT 1 FROM item_categories WHERE item_categories.item_id = alone.id)))
WHERE id IN (SELECT item_id FROM marked_sales);
DROP TABLE marked_sales;

-- Every other approved project gets an empty «المبيعات», with no table yet, after its revenue lines, as project approval adds it (D1).
INSERT INTO items (id, project_id, name, side, sort_order, is_active, built_in)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
       projects.id,
       (SELECT value FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
        WHERE translation_keys.key = 'items.sales' AND translations.language = 'ar'),
       1,
       1 + COALESCE((SELECT MAX(place) FROM (SELECT categories.sort_order AS place FROM categories
                                             WHERE categories.project_id = projects.id AND categories.side = 1
                                             UNION ALL
                                             SELECT alone.sort_order FROM items alone
                                             WHERE alone.project_id = projects.id AND alone.side = 1
                                                 AND NOT EXISTS (SELECT 1 FROM item_categories WHERE item_categories.item_id = alone.id))), -1),
       1, 3
FROM projects
WHERE projects.status IN (0, 1) AND NOT EXISTS (SELECT 1 FROM items WHERE items.project_id = projects.id AND items.built_in = 3);

-- The built-in's entries become sales, so revenue holds none, and every figure keeps its value: a sale brings its money in, as revenue did (R14).
UPDATE entries SET kind = 5
WHERE kind = 2 AND id IN (SELECT entry_tables.entry_id FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id
                          JOIN items ON items.id = item_tables.item_id WHERE items.built_in = 3);

-- +goose Down
SELECT 1;
