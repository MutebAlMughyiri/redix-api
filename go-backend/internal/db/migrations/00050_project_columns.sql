-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A column is the project's, made once on Columns, and a table is a name with the columns ticked for it (redix-api #196 R2, R3, D1): the column
-- sets and the lists go, a list column keeping its choices itself (D4), and a column has one name in every table (D5). Five columns are every
-- table's: the date, the description, the movement type, the account and the amount (R7); each table says whether its entries must give the
-- description (R8), the other four always asked.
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
CREATE UNIQUE INDEX ix_project_columns_project_id_holds ON project_columns (project_id, holds) WHERE holds > 4;
CREATE INDEX ix_project_columns_holds ON project_columns (holds);
CREATE TABLE column_choices (
    id TEXT NOT NULL,
    column_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    sort_order INTEGER NOT NULL,
    is_offered INTEGER CHECK (is_offered IN (0, 1)) NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (column_id) REFERENCES project_columns (id)
) STRICT;
CREATE UNIQUE INDEX ix_column_choices_column_id_name ON column_choices (column_id, name);

-- Each set's column becomes the project's: one per fact of the entry, one per name for a value, the first set's in order (G7). A value column of
-- the name of a fact's is refused here by the name's index; no instance has one. An entry keeps a value under its column's key, and a merged column
-- keeps the first one's key; no instance holds an entry (qa and dev none, prod wiped first, as 00041 refuses its items), so no value is rekeyed.
CREATE TEMP TABLE moved_columns AS
SELECT c.id AS old_id, s.project_id, c.key, c.name, c.holds, c.show_in_reports, c.is_required, c.set_id, s.sort_order AS set_place, c.sort_order AS place,
    FIRST_VALUE(c.id) OVER (PARTITION BY s.project_id, CASE WHEN c.holds > 4 THEN 'fact ' || c.holds ELSE 'value ' || c.name END
        ORDER BY s.sort_order, s.id, c.sort_order, c.id) AS new_id
FROM set_columns c JOIN column_sets s ON s.id = c.set_id;
INSERT INTO project_columns (id, project_id, key, name, holds, show_in_reports, sort_order)
SELECT old_id, project_id, key, name, holds, show_in_reports OR holds IN (5, 6, 7, 9, 13), ROW_NUMBER() OVER (PARTITION BY project_id ORDER BY set_place, set_id, place) - 1
FROM moved_columns WHERE old_id = new_id;
INSERT INTO column_choices (id, column_id, name, sort_order, is_offered)
SELECT list_choices.id, moved_columns.old_id, list_choices.name, list_choices.sort_order, list_choices.is_offered
FROM moved_columns JOIN column_lists ON column_lists.column_id = moved_columns.old_id JOIN list_choices ON list_choices.list_id = column_lists.list_id
WHERE moved_columns.old_id = moved_columns.new_id;
-- Every project has the five fixed columns, after its own, named as those of a new project are.
CREATE TEMP TABLE fixed_columns (holds INTEGER NOT NULL, name TEXT NOT NULL, place INTEGER NOT NULL);
INSERT INTO fixed_columns (holds, name, place) VALUES (5, 'التاريخ', 0), (7, 'الوصف', 1), (13, 'نوع الحركة', 2), (9, 'الحساب', 3), (6, 'المبلغ', 4);
INSERT INTO project_columns (id, project_id, key, name, holds, show_in_reports, sort_order)
SELECT lower(hex(randomblob(4)) || '-' || hex(randomblob(2)) || '-7' || substr(hex(randomblob(2)), 2) || '-8' || substr(hex(randomblob(2)), 2) || '-' || hex(randomblob(6))),
    projects.id, lower(hex(randomblob(16))),
    fixed_columns.name || CASE WHEN EXISTS (SELECT 1 FROM project_columns o WHERE o.project_id = projects.id AND o.name = fixed_columns.name) THEN ' 2' ELSE '' END,
    fixed_columns.holds, 1, (SELECT COUNT(*) FROM project_columns o WHERE o.project_id = projects.id) + fixed_columns.place
FROM projects CROSS JOIN fixed_columns
WHERE NOT EXISTS (SELECT 1 FROM project_columns o WHERE o.project_id = projects.id AND o.holds = fixed_columns.holds);

-- A table ticks what its set held, each as required as it was; the four besides the description always (R13).
CREATE TABLE table_columns (
    table_id TEXT NOT NULL,
    column_id TEXT NOT NULL,
    is_required INTEGER CHECK (is_required IN (0, 1)) NOT NULL,
    PRIMARY KEY (table_id, column_id),
    FOREIGN KEY (table_id) REFERENCES item_tables (id) ON DELETE CASCADE,
    FOREIGN KEY (column_id) REFERENCES project_columns (id)
) STRICT;
CREATE INDEX ix_table_columns_column_id ON table_columns (column_id);
CREATE TEMP TABLE kept_table_columns AS
SELECT item_tables.id AS table_id, moved_columns.new_id AS column_id, MAX(moved_columns.is_required OR moved_columns.holds IN (5, 6, 9, 13)) AS is_required
FROM item_tables JOIN moved_columns ON moved_columns.set_id = item_tables.set_id GROUP BY item_tables.id, moved_columns.new_id
UNION ALL
SELECT item_tables.id, project_columns.id, project_columns.holds <> 7
FROM item_tables JOIN items ON items.id = item_tables.item_id JOIN project_columns ON project_columns.project_id = items.project_id AND project_columns.holds IN (5, 6, 7, 9, 13)
WHERE NOT EXISTS (SELECT 1 FROM moved_columns WHERE moved_columns.set_id = item_tables.set_id AND moved_columns.new_id = project_columns.id);

-- A table no longer names a set, so it is rebuilt without it. The rows naming it are held to account only when the change is kept, and the
-- tables a person is not shown are set aside meanwhile, as removing a table takes those with it.
PRAGMA defer_foreign_keys = ON;
CREATE TEMP TABLE kept_unticked_tables AS SELECT * FROM unticked_tables;
CREATE TEMP TABLE kept_item_tables AS SELECT id, item_id, name, sort_order FROM item_tables;
DROP TABLE item_tables;
CREATE TABLE item_tables (
    id TEXT NOT NULL,
    item_id TEXT NOT NULL,
    name TEXT CHECK (length(name) <= 100) NOT NULL,
    sort_order INTEGER NOT NULL,
    PRIMARY KEY (id),
    FOREIGN KEY (item_id) REFERENCES items (id)
) STRICT;
CREATE INDEX ix_item_tables_item_id ON item_tables (item_id);
INSERT INTO item_tables (id, item_id, name, sort_order) SELECT id, item_id, name, sort_order FROM kept_item_tables;
INSERT INTO unticked_tables SELECT * FROM kept_unticked_tables WHERE NOT EXISTS (SELECT 1 FROM unticked_tables u WHERE u.id = kept_unticked_tables.id);
INSERT INTO table_columns (table_id, column_id, is_required) SELECT table_id, column_id, is_required FROM kept_table_columns;
DROP TABLE kept_unticked_tables;
DROP TABLE kept_item_tables;
DROP TABLE kept_table_columns;
DROP TABLE moved_columns;
DROP TABLE fixed_columns;

DROP TABLE column_lists;
DROP TABLE list_choices;
DROP TABLE lists;
DROP TABLE set_columns;
DROP TABLE column_sets;

-- The words of the three pages and their popups (R1 to R10): Main categories is what التصنيفات والبنود was; the words of column sets and lists go with them.
INSERT INTO translation_keys (id, key, description) VALUES
    ('e1f8125e-e0cd-451a-8376-97ca566109f3', 'items.new', ''),
    ('7c0d187d-4227-4c89-8660-6896c17b32ad', 'tables.new', ''),
    ('3350d90c-e525-4986-92d6-4c020f57636a', 'tables.edit', ''),
    ('406fccb6-ad97-433c-a9c7-72e38909dfbe', 'tables.inTable', ''),
    ('7a09f9f6-1b42-4bfb-b1ae-6b1f4f11e1a6', 'tables.missingColumn', ''),
    ('25ee16ea-92f8-431a-b61f-00972e6b71da', 'tables.untickWarning', ''),
    ('dd366538-24a1-4532-b76b-e70958765e86', 'columns.kind', ''),
    ('f158656f-7eb9-4621-b9a1-6c3d2f521d6e', 'columns.tables', ''),
    ('ccc9b29e-5060-4c48-96fd-e34e3bd679ae', 'columns.choiceName', ''),
    ('b823abe6-5ea2-4d22-8586-f8ce12b92905', 'columns.newChoice', ''),
    ('3852be74-98de-4833-8e6e-85a7e322068f', 'columns.offered', ''),
    ('57d6b356-74fa-4fda-bc92-6f53675d1488', 'columns.choiceNameTaken', ''),
    ('b7b5f2c2-862a-4be0-978f-9af4b060ca59', 'categories.unknownColumn', ''),
    ('17ceda41-1662-4efd-be9a-8b21b857c76a', 'projects.loadFile.projectFileTooOld', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('cd9866f4-075b-498b-af9d-8a0f77148b87', (SELECT id FROM translation_keys WHERE key = 'items.new'), 'ar', 'بند جديد'),
    ('20735692-1888-4fc7-9ca6-a0db9bdc0d4b', (SELECT id FROM translation_keys WHERE key = 'items.new'), 'en', 'New item'),
    ('c77ca022-c848-47aa-bb3a-1d94b35269ec', (SELECT id FROM translation_keys WHERE key = 'tables.new'), 'ar', 'جدول جديد'),
    ('a1142dc7-7eec-48cd-bd00-bd46f5757a58', (SELECT id FROM translation_keys WHERE key = 'tables.new'), 'en', 'New table'),
    ('cf94e02e-1682-4f64-8d3a-7738a367533b', (SELECT id FROM translation_keys WHERE key = 'tables.edit'), 'ar', 'تعديل الجدول'),
    ('8dce3e7b-2dc4-40c3-8fe8-df6beaaa2268', (SELECT id FROM translation_keys WHERE key = 'tables.edit'), 'en', 'Edit table'),
    ('c14d5d87-309d-46fa-b767-d528092742ae', (SELECT id FROM translation_keys WHERE key = 'tables.inTable'), 'ar', 'في الجدول'),
    ('ad5f5ff3-6197-406c-be7a-d76fac4ca9a9', (SELECT id FROM translation_keys WHERE key = 'tables.inTable'), 'en', 'In the table'),
    ('b1195ac9-cc20-4da2-979a-f86767e5b39a', (SELECT id FROM translation_keys WHERE key = 'tables.missingColumn'), 'ar', 'عمود ناقص؟ أضفه في الأعمدة'),
    ('08eee0be-5112-458c-8c89-4bf396e9dcbe', (SELECT id FROM translation_keys WHERE key = 'tables.missingColumn'), 'en', 'A column missing? Add it on Columns'),
    ('71c037e2-30c1-49cf-a955-a2f4323e371f', (SELECT id FROM translation_keys WHERE key = 'tables.untickWarning'), 'ar', '«{0}»: تُحذف قيمته من {1} قيدًا في هذا الجدول، ويبقى ما كان في السجل. احفظ مرة أخرى للتأكيد.'),
    ('90a9e4c7-c4cd-4500-8281-a7eaca52a385', (SELECT id FROM translation_keys WHERE key = 'tables.untickWarning'), 'en', '{0}: its value goes from {1} entries of this table, History keeping what was. Save again to confirm.'),
    ('40823210-d3d8-44cb-ab19-8a6e6546f13c', (SELECT id FROM translation_keys WHERE key = 'columns.kind'), 'ar', 'النوع'),
    ('027dfb67-021c-46d1-97e1-2847b7056bbb', (SELECT id FROM translation_keys WHERE key = 'columns.kind'), 'en', 'Kind'),
    ('8157bda0-e5f5-4d78-9ae4-f417b77ae3a8', (SELECT id FROM translation_keys WHERE key = 'columns.tables'), 'ar', 'الجداول'),
    ('05214d4d-95ea-4063-a581-ea7df952d15e', (SELECT id FROM translation_keys WHERE key = 'columns.tables'), 'en', 'Tables'),
    ('6f6e739c-83d9-48bd-bb66-2ce7f818f824', (SELECT id FROM translation_keys WHERE key = 'columns.choiceName'), 'ar', 'اسم الخيار'),
    ('620bf639-7a87-45d8-9b29-406491573ed8', (SELECT id FROM translation_keys WHERE key = 'columns.choiceName'), 'en', 'Choice name'),
    ('c3bb811e-b4ea-4fe7-81b5-af26949bbb8f', (SELECT id FROM translation_keys WHERE key = 'columns.newChoice'), 'ar', 'خيار جديد'),
    ('9383a1ae-dc21-4c8c-ab00-03f5179af9ec', (SELECT id FROM translation_keys WHERE key = 'columns.newChoice'), 'en', 'New choice'),
    ('15de7828-b0ce-4f0f-b2f9-0ce7c99ffae7', (SELECT id FROM translation_keys WHERE key = 'columns.offered'), 'ar', 'متاح'),
    ('4837d09e-4488-4b26-a0ff-a0a37efc6450', (SELECT id FROM translation_keys WHERE key = 'columns.offered'), 'en', 'Offered'),
    ('be2d4063-bfd6-4630-bf9c-4bfbbddf75ad', (SELECT id FROM translation_keys WHERE key = 'columns.choiceNameTaken'), 'ar', 'يوجد خيار بهذا الاسم.'),
    ('ad050d1b-b8d4-49bc-86bc-ce0ceaae6bcf', (SELECT id FROM translation_keys WHERE key = 'columns.choiceNameTaken'), 'en', 'A choice has this name.'),
    ('6f2a2112-21c6-4523-a8dc-3864a9eb0b30', (SELECT id FROM translation_keys WHERE key = 'categories.unknownColumn'), 'ar', '«{1}» ليس من أعمدة المشروع.'),
    ('15bbddd7-8ed2-4c58-b633-724309f6b97a', (SELECT id FROM translation_keys WHERE key = 'categories.unknownColumn'), 'en', '“{1}” is not a column of the project.'),
    ('78afb326-68a8-4fa2-af54-545b833c790f', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.projectFileTooOld'), 'ar', 'الملف من إصدار أقدم من REDIX فلا يُقرأ. صدّر الجداول مرة أخرى.'),
    ('83c5399a-752c-4d31-bcd4-775c905207ad', (SELECT id FROM translation_keys WHERE key = 'projects.loadFile.projectFileTooOld'), 'en', 'The file is from an older version of REDIX, so it is not read. Export the tables again.');

UPDATE translations SET value = 'التصنيفات الرئيسية' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.title');
UPDATE translations SET value = 'Main categories' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.title');
UPDATE translations SET value = 'عمود جديد' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.new');
UPDATE translations SET value = 'New column' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.new');
UPDATE translations SET value = 'اسحب لتغيير الترتيب، وهو ترتيب كل جدول وترتيب إضافة القيد.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.hint');
UPDATE translations SET value = 'Drag to reorder. It is the order of every table and of Add entry.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.hint');
UPDATE translations SET value = 'في المشروع عمود يحمله.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.holdsTaken');
UPDATE translations SET value = 'A column of the project holds it.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.holdsTaken');
UPDATE translations SET value = 'الأعمدة الثابتة لا تُحذف وتبقى في التقارير.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');
UPDATE translations SET value = 'The fixed columns are not removed and stay in the reports.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.fixedColumn');
UPDATE translations SET value = 'الجداول التي تستخدمه: {0}. أي تغيير هنا يغيّرها.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.usedBy');
UPDATE translations SET value = 'Tables using it: {0}. A change here changes them.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'columns.usedBy');
UPDATE translations SET value = replace(value, 'الأعمدة والقوائم والتصنيفات', 'الأعمدة والتصنيفات') WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileWhat');
UPDATE translations SET value = replace(value, 'Missing columns, lists, categories', 'Missing columns, categories') WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'projects.loadFileWhat');
DELETE FROM translation_keys WHERE key LIKE 'columnSets.%' OR key LIKE 'lists.%' OR key IN (
    'columns.addHere', 'columns.newSet', 'columns.holdsEntry', 'columns.holdsLists', 'columns.holdsValues', 'columns.asPrinted', 'tables.own', 'tables.columnsOf', 'tables.add', 'categories.setNeeded', 'categories.addItem', 'categories.noTableMatch', 'projects.importPart.columnSets', 'projects.importPart.lists', 'projects.loadFile.unknownSet');

-- +goose Down
SELECT 1;
