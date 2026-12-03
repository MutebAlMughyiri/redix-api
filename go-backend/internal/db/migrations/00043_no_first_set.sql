-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A new project holds no column set and no list (redix-api #193 R43): the ones every project was given go from each where nothing uses them.
DELETE FROM column_lists WHERE column_id IN (SELECT c.id FROM set_columns c JOIN column_sets s ON s.id = c.set_id
    WHERE s.name = 'أعمدة رأس المال' AND NOT EXISTS (SELECT 1 FROM item_tables t WHERE t.set_id = s.id));
DELETE FROM set_columns WHERE set_id IN (SELECT s.id FROM column_sets s
    WHERE s.name = 'أعمدة رأس المال' AND NOT EXISTS (SELECT 1 FROM item_tables t WHERE t.set_id = s.id));
DELETE FROM column_sets WHERE name = 'أعمدة رأس المال' AND NOT EXISTS (SELECT 1 FROM item_tables t WHERE t.set_id = column_sets.id);
DELETE FROM list_choices WHERE list_id IN (SELECT l.id FROM lists l
    WHERE l.name = 'نوع الحركة' AND NOT EXISTS (SELECT 1 FROM column_lists u WHERE u.list_id = l.id));
DELETE FROM lists WHERE name = 'نوع الحركة' AND NOT EXISTS (SELECT 1 FROM column_lists u WHERE u.list_id = lists.id);
-- A table typed without columns says so (R44).
INSERT INTO translation_keys (id, key, description) VALUES
    ('17747c2b-ea08-4b38-8b76-96d846651e49', 'categories.setNeeded', ''),
    ('20836371-bc2a-4768-bcc3-efa29a857c10', 'contracts.setNeeded', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('08bc6c1f-cfcc-450f-99e7-a832f043caff', '17747c2b-ea08-4b38-8b76-96d846651e49', 'ar', 'لا توجد أعمدة لهذا الجدول. أضف مجموعة أعمدة أولًا، ثم اخترها.'),
    ('1be0cf4c-55dc-4bd8-b658-052551c65823', '17747c2b-ea08-4b38-8b76-96d846651e49', 'en', 'This table has no columns. Add a column set first, then choose it.'),
    ('3ff6218b-d5e0-4f1b-9f7f-ead8525485d5', '20836371-bc2a-4768-bcc3-efa29a857c10', 'ar', 'لا توجد أعمدة لهذا الجدول. أضف مجموعة أعمدة أولًا، ثم اخترها.'),
    ('76fff570-011e-4bce-9b1a-39fe23f9002e', '20836371-bc2a-4768-bcc3-efa29a857c10', 'en', 'This table has no columns. Add a column set first, then choose it.');

-- +goose Down
SELECT 1;
