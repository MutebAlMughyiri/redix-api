-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A return in one field (findings row 517, approved 12 Dec 2026): a column's action goes for good, since «سحب مبلغ» and a toggle ticked count the
-- amount × −1 by what they are (R5, D2), and a table takes one such minus column at most (R6, D3).

-- A table ticking the movement type keeps it and lets its toggles go (D5). No database held an entry ticking such a toggle (measured 12 Dec on prod,
-- qa, dev and the PC's dev), so no total moves; and none ticked two toggles.
DELETE FROM table_columns
WHERE column_id IN (SELECT id FROM project_columns WHERE holds = 14)
  AND table_id IN (SELECT table_columns.table_id FROM table_columns JOIN project_columns ON project_columns.id = table_columns.column_id
                   WHERE project_columns.holds = 13);

-- SQLite drops no column a foreign key names, so project_columns is rebuilt without its action, every row coming back as it was. Every movement
-- type and toggle held × −1 (measured 12 Dec), so no amount counts otherwise.
PRAGMA defer_foreign_keys = ON;
CREATE TEMP TABLE kept_project_columns AS SELECT * FROM project_columns;
DROP TABLE project_columns;
CREATE TABLE project_columns (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    key TEXT CHECK (length(key) <= 50) NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    holds INTEGER NOT NULL,
    show_in_reports INTEGER CHECK (show_in_reports IN (0, 1)) NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (holds) REFERENCES lk_column_holds (id)
) STRICT;
CREATE UNIQUE INDEX ix_project_columns_project_id_key ON project_columns (project_id, key);
CREATE UNIQUE INDEX ix_project_columns_project_id_name ON project_columns (project_id, name);
CREATE UNIQUE INDEX ix_project_columns_project_id_holds ON project_columns (project_id, holds) WHERE holds BETWEEN 5 AND 13;
CREATE INDEX ix_project_columns_holds ON project_columns (holds);
INSERT INTO project_columns (id, project_id, key, name, holds, show_in_reports, sort_order)
SELECT id, project_id, key, name, holds, show_in_reports, sort_order FROM kept_project_columns;
DROP TABLE kept_project_columns;
DROP TABLE lk_column_action;

-- The words: the action's go, the refusals are named for the minus, and a swap warns before it hands entries over.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('columns.action', 'action.none', 'action.negate',
    'columns.invalidAction', 'columns.actionCounted', 'categories.actionCounted'));
DELETE FROM translation_keys WHERE key IN ('columns.action', 'action.none', 'action.negate', 'columns.invalidAction', 'columns.actionCounted',
    'categories.actionCounted');

INSERT INTO translation_keys (id, key, description) VALUES
    ('81f035ac-500d-4d51-8998-c2805de491f0', 'columns.minusCounted', ''),
    ('bf914b58-dc0a-4377-84ad-c4116f2318b0', 'categories.minusCounted', ''),
    ('23e1b68d-83fb-41ce-addb-bba36a7b5292', 'categories.oneMinus', ''),
    ('5e00b84b-27ab-4143-ba12-d1ce8f14fb6f', 'tables.handOverWarning', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('36a273de-fc75-46e5-961b-c87101a7b45f', (SELECT id FROM translation_keys WHERE key = 'columns.minusCounted'), 'ar', 'القيود التي يجعلها هذا العمود سالبةً: {0}. بدّله في جداولها بعمود آخر يجعل المبلغ سالبًا أولاً.'),
    ('1d4681f8-752c-43bb-984a-51fcafe7b321', (SELECT id FROM translation_keys WHERE key = 'columns.minusCounted'), 'en', 'Entries this column makes negative: {0}. Swap it on their tables for another column that makes the amount negative first.'),
    ('2856e7a8-b572-4443-8576-2844bdab1509', (SELECT id FROM translation_keys WHERE key = 'categories.minusCounted'), 'ar', 'القيود التي يجعلها سالبةً عمودٌ أزلته من الجدول: {0}. اختر مكانه عمودًا آخر يجعل المبلغ سالبًا ليأخذها، أو أبقِه.'),
    ('9bd26770-4060-4cfb-99c9-a59af6b1b703', (SELECT id FROM translation_keys WHERE key = 'categories.minusCounted'), 'en', 'Entries made negative by a column taken off this table: {0}. Tick another column that makes the amount negative in its place to take them, or keep it.'),
    ('dc654888-02c7-41ee-9a25-61dd98024595', (SELECT id FROM translation_keys WHERE key = 'categories.oneMinus'), 'ar', 'يأخذ الجدول عمودًا واحدًا يجعل المبلغ سالبًا: نوع الحركة أو عمود نعم أو لا.'),
    ('1bfae469-9f4e-41d3-a947-6342df9d5465', (SELECT id FROM translation_keys WHERE key = 'categories.oneMinus'), 'en', 'A table takes one column that makes the amount negative: a movement type or a Yes or no column.'),
    ('4b9f93de-94d3-44dc-9e9f-a5e7c1de63c3', (SELECT id FROM translation_keys WHERE key = 'tables.handOverWarning'), 'ar', '«{0}»: ينتقل من {1} قيدًا في هذا الجدول إلى «{2}»، والمبلغ كما هو، ويبقى ما كان في السجل. احفظ مرة أخرى للتأكيد.'),
    ('41d4fd55-e6f0-4693-abd2-86c63648af2d', (SELECT id FROM translation_keys WHERE key = 'tables.handOverWarning'), 'en', '{0}: moves from {1} entries of this table to {2}, the amount as it was, History keeping what was. Save again to confirm.');

UPDATE translations SET value = 'نعم أو لا، المبلغ × −1 عند التأشير'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.typeToggle');
UPDATE translations SET value = 'Yes or no, amount × −1 when ticked'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.typeToggle');

-- +goose Down
SELECT 1;
