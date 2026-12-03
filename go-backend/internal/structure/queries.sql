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

-- name: TablesOf :many
-- Every table of a project's items, in order (redix-api #193 R22), under the name it shows - a contract its contractor's -, with its kind - 0
-- named, 1 a contract - and whether it takes entries: a contract stopped takes none.
SELECT sqlc.embed(item_tables), CAST(COALESCE(suppliers.name, NULLIF(item_tables.name, ''), items.name) AS TEXT) AS title, CAST(contracts.id IS NOT NULL AS INTEGER) AS kind,
    CAST(COALESCE(contracts.is_active, 1) AS INTEGER) AS is_active
FROM item_tables JOIN items ON items.id = item_tables.item_id
    LEFT JOIN contracts ON contracts.id = item_tables.id LEFT JOIN suppliers ON suppliers.id = contracts.supplier_id
WHERE items.project_id = ? ORDER BY item_tables.sort_order, item_tables.id;

-- name: ColumnSetsOf :many
-- A project's column sets, in order (redix-api #193 R11).
SELECT * FROM column_sets WHERE project_id = ? ORDER BY sort_order, id;

-- name: SetColumnsOf :many
-- The columns of every set of a project, each with the list it offers, '' for none.
SELECT sqlc.embed(set_columns), COALESCE(column_lists.list_id, '') AS list_id
FROM set_columns JOIN column_sets ON column_sets.id = set_columns.set_id LEFT JOIN column_lists ON column_lists.column_id = set_columns.id
WHERE column_sets.project_id = ? ORDER BY set_columns.sort_order, set_columns.id;

-- name: ListsOf :many
-- A project's own lists, in order (redix-api #193 R9).
SELECT * FROM lists WHERE project_id = ? ORDER BY sort_order, id;

-- name: ListChoicesOf :many
-- The choices of every list of a project, the stopped ones included, in order.
SELECT list_choices.* FROM list_choices JOIN lists ON lists.id = list_choices.list_id WHERE lists.project_id = ? ORDER BY list_choices.sort_order, list_choices.id;

-- name: ItemHasEntries :one
-- Whether an entry is in a table of the item.
SELECT EXISTS (SELECT 1 FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id WHERE item_tables.item_id = sqlc.arg(item_id));

-- name: TableHasEntries :one
SELECT EXISTS (SELECT 1 FROM entry_tables WHERE entry_tables.table_id = sqlc.arg(table_id));

-- name: SaveCategory :exec
INSERT INTO categories (id, project_id, name, sort_order, is_active, is_revenue) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order, is_active = excluded.is_active;

-- name: RemoveCategory :exec
DELETE FROM categories WHERE id = ?;

-- name: SaveItem :exec
INSERT INTO items (id, project_id, name, type, sort_order, is_active, shows_table_percentages) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, type = excluded.type, sort_order = excluded.sort_order, is_active = excluded.is_active,
    shows_table_percentages = excluded.shows_table_percentages;

-- name: SaveItemCategory :exec
INSERT INTO item_categories (item_id, category_id) VALUES (?, ?) ON CONFLICT (item_id) DO UPDATE SET category_id = excluded.category_id;

-- name: RemoveItemCategory :exec
DELETE FROM item_categories WHERE item_id = ?;

-- name: SaveTable :exec
INSERT INTO item_tables (id, item_id, name, set_id, sort_order) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET item_id = excluded.item_id, name = excluded.name, set_id = excluded.set_id, sort_order = excluded.sort_order;

-- name: RemoveTable :exec
DELETE FROM item_tables WHERE id = ?;

-- name: SaveColumnSet :exec
INSERT INTO column_sets (id, project_id, name, sort_order) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order;

-- name: RemoveColumnSet :exec
DELETE FROM column_sets WHERE id = ?;

-- name: SaveSetColumn :exec
INSERT INTO set_columns (id, set_id, key, name, holds, is_required, show_in_reports, sort_order) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, is_required = excluded.is_required, show_in_reports = excluded.show_in_reports,
    sort_order = excluded.sort_order;

-- name: RemoveSetColumn :exec
DELETE FROM set_columns WHERE id = ?;

-- name: AddColumnList :exec
INSERT INTO column_lists (column_id, list_id) VALUES (?, ?);

-- name: RemoveColumnList :exec
DELETE FROM column_lists WHERE column_id = ?;

-- name: SaveList :exec
INSERT INTO lists (id, project_id, name, sort_order) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order;

-- name: RemoveList :exec
DELETE FROM lists WHERE id = ?;

-- name: SaveListChoice :exec
INSERT INTO list_choices (id, list_id, name, sign, sort_order, is_offered) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sign = excluded.sign, sort_order = excluded.sort_order, is_offered = excluded.is_offered;

-- name: RemoveListChoice :exec
DELETE FROM list_choices WHERE id = ?;
