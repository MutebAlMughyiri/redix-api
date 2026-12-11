-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Columns with an action (redix-api #211, approved 11 Dec 2026): what a column does to its entry's amount when the entry sets it on, none or the
-- amount × −1, from a lookup as what it holds is (R15, D6); a new kind, a toggle, on or off (D9); and the movement type an entry chose, kept in its
-- own place rather than read back from the amount's sign (D8).
CREATE TABLE lk_column_action (
    id INTEGER NOT NULL,
    name TEXT CHECK (length(name) <= 30) NOT NULL,
    PRIMARY KEY (id)
) STRICT;
INSERT INTO lk_column_action (id, name) VALUES (0, 'None'), (1, 'Negate');
CREATE TABLE lk_movement_type (
    id INTEGER NOT NULL,
    name TEXT CHECK (length(name) <= 30) NOT NULL,
    PRIMARY KEY (id)
) STRICT;
INSERT INTO lk_movement_type (id, name) VALUES (0, 'None'), (1, 'Plus'), (2, 'Minus');
INSERT INTO lk_column_holds (id, name) VALUES (14, 'Toggle');

-- SQLite adds no column that references a lookup with a default, so both tables are rebuilt with theirs (D12). No table that names either takes
-- its rows with it, so every row comes back as it was, and the references are held to account only when the change is kept.
PRAGMA defer_foreign_keys = ON;

-- A project's «نوع الحركة» counts × −1, as its «سحب مبلغ» did, so no total moves (D3, D8). One column of each fact per project; a toggle, a value
-- kept under its key, may be any number.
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
    action INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (holds) REFERENCES lk_column_holds (id),
    FOREIGN KEY (action) REFERENCES lk_column_action (id)
) STRICT;
CREATE UNIQUE INDEX ix_project_columns_project_id_key ON project_columns (project_id, key);
CREATE UNIQUE INDEX ix_project_columns_project_id_name ON project_columns (project_id, name);
CREATE UNIQUE INDEX ix_project_columns_project_id_holds ON project_columns (project_id, holds) WHERE holds BETWEEN 5 AND 13;
CREATE INDEX ix_project_columns_holds ON project_columns (holds);
CREATE INDEX ix_project_columns_action ON project_columns (action);
INSERT INTO project_columns (id, project_id, key, name, holds, show_in_reports, sort_order, action)
SELECT id, project_id, key, name, holds, show_in_reports, sort_order, CASE WHEN holds = 13 THEN 1 ELSE 0 END FROM kept_project_columns;
DROP TABLE kept_project_columns;

-- Every entry asked «نوع الحركة» until now, so its sign says which it chose.
CREATE TEMP TABLE kept_entries AS SELECT * FROM entries;
DROP TABLE entries;
CREATE TABLE entries (
    id TEXT NOT NULL,
    project_id TEXT NOT NULL,
    kind INTEGER NOT NULL,
    status INTEGER NOT NULL,
    entry_date TEXT NOT NULL,
    amount INTEGER NOT NULL,
    description TEXT CHECK (length(description) <= 2000) NOT NULL,
    created_by_user_id TEXT NOT NULL,
    created_at TEXT NOT NULL,
    approved_at TEXT NOT NULL,
    column_values TEXT CHECK (json_valid(column_values)) NOT NULL DEFAULT '{}',
    number INTEGER NOT NULL DEFAULT 0,
    movement INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (id),
    FOREIGN KEY (kind) REFERENCES lk_entry_kind (id),
    FOREIGN KEY (status) REFERENCES lk_entry_status (id),
    FOREIGN KEY (project_id) REFERENCES projects (id),
    FOREIGN KEY (created_by_user_id) REFERENCES users (id),
    FOREIGN KEY (movement) REFERENCES lk_movement_type (id)
) STRICT;
CREATE INDEX ix_entries_created_by_user_id ON entries (created_by_user_id);
CREATE INDEX ix_entries_kind ON entries (kind);
CREATE UNIQUE INDEX ix_entries_project_id_number ON entries (project_id, number);
CREATE INDEX ix_entries_status ON entries (status);
CREATE INDEX ix_entries_movement ON entries (movement);
CREATE INDEX ix_entries_project_id_created_at_number ON entries (project_id, created_at, number);
CREATE INDEX ix_entries_project_id_status_created_at_number ON entries (project_id, status, created_at, number, kind, amount, id);
INSERT INTO entries (id, project_id, kind, status, entry_date, amount, description, created_by_user_id, created_at, approved_at, column_values, number, movement)
SELECT id, project_id, kind, status, entry_date, amount, description, created_by_user_id, created_at, approved_at, column_values, number,
    CASE WHEN amount < 0 THEN 2 ELSE 1 END
FROM kept_entries;
DROP TABLE kept_entries;

-- The words of a toggle and of an action, and the two refusals that go: an entry without «نوع الحركة» now adds its amount (D2),
-- and no sign asks a description (D5).
INSERT INTO translation_keys (id, key, description) VALUES
    ('6ed5e38e-3b02-480a-b996-e78e98181278', 'columns.typeToggle', ''),
    ('8aa23f2f-3f76-474e-a70d-c096aa59f00c', 'columns.action', ''),
    ('f187959f-df68-4c20-bf8d-e77a0ffb7960', 'action.none', ''),
    ('bd80e160-0ff6-46a1-896e-690d01c637de', 'action.negate', ''),
    ('d2e47d4b-396e-4c0d-ba5d-702ac57e0712', 'toggle.on', ''),
    ('5604d1df-fdd1-4b2c-83d8-631e72d5afd9', 'columns.actionCounted', ''),
    ('33ab1122-17fa-4857-b39c-e56df4941dd7', 'columns.invalidAction', ''),
    ('ebde0e80-aa1c-493d-9c04-9a366dc7a424', 'categories.actionCounted', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('84b9cfeb-92fb-40cf-8fa0-061b4c90049d', (SELECT id FROM translation_keys WHERE key = 'columns.typeToggle'), 'ar', 'نعم أو لا'),
    ('d7425245-f724-4b96-bd95-23f6dd8912db', (SELECT id FROM translation_keys WHERE key = 'columns.typeToggle'), 'en', 'Yes or no'),
    ('af262eb6-faf7-4bce-b507-5e33d61e0e72', (SELECT id FROM translation_keys WHERE key = 'columns.action'), 'ar', 'الإجراء'),
    ('5ac28434-6ec9-40c5-bb77-154233139e0b', (SELECT id FROM translation_keys WHERE key = 'columns.action'), 'en', 'Action'),
    ('fc35211b-83f2-44da-a3d1-fb9150197a0c', (SELECT id FROM translation_keys WHERE key = 'action.none'), 'ar', 'بلا إجراء'),
    ('75bdb54f-2196-4f21-84bb-9ddec2679486', (SELECT id FROM translation_keys WHERE key = 'action.none'), 'en', 'None'),
    ('1bb002ec-74c7-4219-802f-d6b6b6e823ed', (SELECT id FROM translation_keys WHERE key = 'action.negate'), 'ar', 'المبلغ × −1'),
    ('56609721-1705-4935-a3a3-d8888166e76b', (SELECT id FROM translation_keys WHERE key = 'action.negate'), 'en', 'Amount × −1'),
    ('144d52b1-1f26-48a6-bab8-aec0d3f09599', (SELECT id FROM translation_keys WHERE key = 'toggle.on'), 'ar', 'نعم'),
    ('68bdb4b1-9120-4dee-b938-ec3ec2f599e9', (SELECT id FROM translation_keys WHERE key = 'toggle.on'), 'en', 'Yes'),
    ('623bee6c-085b-4f85-8ab1-14017adf899a', (SELECT id FROM translation_keys WHERE key = 'columns.actionCounted'), 'ar', 'القيود التي تحتسب إجراء هذا العمود: {0}. عدّلها أولاً.'),
    ('70123fde-9bef-4897-8547-8118e2bdd0a6', (SELECT id FROM translation_keys WHERE key = 'columns.actionCounted'), 'en', 'Entries counting this column''s action: {0}. Change them first.'),
    ('257210e2-e08c-4598-b2fa-6d6d832c47a2', (SELECT id FROM translation_keys WHERE key = 'columns.invalidAction'), 'ar', 'هذا العمود لا يحمل إجراءً.'),
    ('60b69c32-b516-47bc-9474-b81ea393774a', (SELECT id FROM translation_keys WHERE key = 'columns.invalidAction'), 'en', 'This column cannot carry an action.'),
    ('3129e7f1-3bee-4294-9356-1e9af50b8c54', (SELECT id FROM translation_keys WHERE key = 'categories.actionCounted'), 'ar', 'القيود التي تحتسب إجراء عمود أزلته من الجدول: {0}. عدّلها أولاً.'),
    ('3bbeaa83-8040-4ea4-a692-f68c3923bceb', (SELECT id FROM translation_keys WHERE key = 'categories.actionCounted'), 'en', 'Entries counting the action of a column taken off this table: {0}. Change them first.');

DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('expenses.movementNeeded', 'expenses.deductionNeedsDescription'));
DELETE FROM translation_keys WHERE key IN ('expenses.movementNeeded', 'expenses.deductionNeedsDescription');

-- +goose Down
SELECT 1;
