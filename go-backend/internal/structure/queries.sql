-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: CategoriesOf :many
-- A project's main categories, disabled ones included, in order (AC-39.1).
SELECT * FROM categories WHERE project_id = ? ORDER BY sort_order, id;

-- name: CategoryOf :one
SELECT * FROM categories WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: ItemCategoriesOf :many
-- Which main category each of a project's items is in; an item standing alone has no row (redix-api #193 R19).
SELECT item_categories.* FROM item_categories JOIN items ON items.id = item_categories.item_id WHERE items.project_id = ?;

-- name: ItemsOf :many
-- Every item of a project, disabled ones included.
SELECT * FROM items WHERE project_id = ? ORDER BY sort_order, id;

-- name: ItemOf :one
-- The item if it belongs to the project: the one answer to whether an item is a project's, so one project's route never reaches another's rows (BR-33).
SELECT * FROM items WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: DistributionTablesOf :many
-- Each table of a project's profit distributions with the capital table it is for (redix-api #226 D2).
SELECT distribution_tables.* FROM distribution_tables JOIN item_tables ON item_tables.id = distribution_tables.table_id
    JOIN items ON items.id = item_tables.item_id WHERE items.project_id = ?;

-- name: TablesOf :many
-- Every table of a project's items, in order (redix-api #193 R22), under the name it shows - its item's name when it has none (R30) -, with its
-- kind - 0 named, 1 a contract (redix-api #197) - and whether it takes entries: a contract stopped takes none.
SELECT sqlc.embed(item_tables), CAST(COALESCE(NULLIF(item_tables.name, ''), items.name) AS TEXT) AS title, CAST(contracts.id IS NOT NULL AS INTEGER) AS kind,
    CAST(COALESCE(contracts.is_active, 1) AS INTEGER) AS is_active
FROM item_tables JOIN items ON items.id = item_tables.item_id
    LEFT JOIN contracts ON contracts.id = item_tables.id
WHERE items.project_id = ? ORDER BY item_tables.sort_order, item_tables.id;

-- name: ItemHasEntries :one
-- Whether an entry is in a table of the item.
SELECT EXISTS (SELECT 1 FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id WHERE item_tables.item_id = sqlc.arg(item_id));

-- name: TableHasEntries :one
SELECT EXISTS (SELECT 1 FROM entry_tables WHERE entry_tables.table_id = sqlc.arg(table_id));

-- name: SaveCategory :exec
INSERT INTO categories (id, project_id, name, sort_order, is_active, side) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order, is_active = excluded.is_active;

-- name: RemoveCategory :exec
DELETE FROM categories WHERE id = ?;

-- name: SaveItem :exec
INSERT INTO items (id, project_id, name, side, sort_order, is_active, built_in) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, side = excluded.side, sort_order = excluded.sort_order, is_active = excluded.is_active;

-- name: SaveItemCategory :exec
INSERT INTO item_categories (item_id, category_id) VALUES (?, ?) ON CONFLICT (item_id) DO UPDATE SET category_id = excluded.category_id;

-- name: RemoveItemCategory :exec
DELETE FROM item_categories WHERE item_id = ?;

-- name: RemoveItem :exec
DELETE FROM items WHERE id = ?;

-- name: SaveTable :exec
INSERT INTO item_tables (id, item_id, name, sort_order) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET item_id = excluded.item_id, name = excluded.name, sort_order = excluded.sort_order;

-- name: CapitalTableIsNamed :one
-- Whether a partner's table in profit distributions is for the table (redix-api #226 G3).
SELECT EXISTS (SELECT 1 FROM distribution_tables WHERE distribution_tables.capital_table_id = sqlc.arg(table_id));

-- name: ItemWordsIn :many
-- The words of language an item is named by, a built-in one's among them (findings row 660): the few keys GLOB finds on the key's index first,
-- CROSS JOIN keeping that order, then each one's word; joined the other way, SQLite read every word of the language on each list.
SELECT translation_keys.key, translations.value
FROM translation_keys CROSS JOIN translations ON translations.translation_key_id = translation_keys.id
WHERE translations.language = sqlc.arg(language) AND translation_keys.key GLOB 'items.*';

-- name: SaveDistributionTable :exec
INSERT INTO distribution_tables (table_id, capital_table_id) VALUES (?, ?) ON CONFLICT (table_id) DO UPDATE SET capital_table_id = excluded.capital_table_id;

-- name: RemoveTable :exec
DELETE FROM item_tables WHERE id = ?;

-- name: ProjectColumnsOf :many
-- A project's columns, in the one order every table and Add entry follow (redix-api #196 R2, D3).
SELECT * FROM project_columns WHERE project_id = ? ORDER BY sort_order, id;

-- name: TableColumnsOf :many
-- The columns every table of a project ticks, each with whether its entries must give it (redix-api #196 R3, R8), each table's in the project's
-- one order (D3): the ticks an item's tables are read with, without the columns themselves (redix-api #240 Q2).
SELECT table_columns.* FROM table_columns JOIN item_tables ON item_tables.id = table_columns.table_id JOIN items ON items.id = item_tables.item_id
    JOIN project_columns ON project_columns.id = table_columns.column_id AND project_columns.project_id = items.project_id
WHERE items.project_id = ?
ORDER BY project_columns.sort_order, project_columns.id;

-- name: ColumnChoicesOf :many
-- The choices of every list column of a project, the stopped ones included, in order (redix-api #196 D4).
SELECT column_choices.* FROM column_choices JOIN project_columns ON project_columns.id = column_choices.column_id
WHERE project_columns.project_id = ? ORDER BY column_choices.sort_order, column_choices.id;

-- name: SaveProjectColumn :exec
INSERT INTO project_columns (id, project_id, key, name, holds, show_in_reports, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, show_in_reports = excluded.show_in_reports, sort_order = excluded.sort_order;

-- name: RemoveProjectColumn :exec
DELETE FROM project_columns WHERE id = ?;

-- name: SaveTableColumn :exec
INSERT INTO table_columns (table_id, column_id, is_required) VALUES (?, ?, ?)
ON CONFLICT (table_id, column_id) DO UPDATE SET is_required = excluded.is_required;

-- name: RemoveTableColumn :exec
DELETE FROM table_columns WHERE table_id = ? AND column_id = ?;

-- name: SaveColumnChoice :exec
INSERT INTO column_choices (id, column_id, name, sort_order, is_offered) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order, is_offered = excluded.is_offered;

-- name: RemoveColumnChoice :exec
DELETE FROM column_choices WHERE id = ?;
