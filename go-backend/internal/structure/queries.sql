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

-- name: SubgroupsOf :many
-- The subgroups of every item of a project.
SELECT subgroups.* FROM subgroups JOIN items ON items.id = subgroups.item_id WHERE items.project_id = ? ORDER BY subgroups.sort_order, subgroups.id;

-- name: SubgroupsOfItem :many
SELECT * FROM subgroups WHERE item_id = ? ORDER BY sort_order, id;

-- name: ColumnSetsOf :many
-- A project's column sets, in order (redix-api #193 R11).
SELECT * FROM column_sets WHERE project_id = ? ORDER BY sort_order, id;

-- name: SetColumnsOf :many
-- The columns of every set of a project, each with the list it offers, '' for none.
SELECT sqlc.embed(set_columns), COALESCE(column_lists.list_id, '') AS list_id
FROM set_columns JOIN column_sets ON column_sets.id = set_columns.set_id LEFT JOIN column_lists ON column_lists.column_id = set_columns.id
WHERE column_sets.project_id = ? ORDER BY set_columns.sort_order, set_columns.id;

-- name: ItemColumnSetsOf :many
-- The sets a project's items point at, one for their tables and one for their contracts.
SELECT item_column_sets.* FROM item_column_sets JOIN items ON items.id = item_column_sets.item_id WHERE items.project_id = ?;

-- name: ListsOf :many
-- A project's own lists, in order (redix-api #193 R9).
SELECT * FROM lists WHERE project_id = ? ORDER BY sort_order, id;

-- name: ListChoicesOf :many
-- The choices of every list of a project, the stopped ones included, in order.
SELECT list_choices.* FROM list_choices JOIN lists ON lists.id = list_choices.list_id WHERE lists.project_id = ? ORDER BY list_choices.sort_order, list_choices.id;

-- name: ItemHasEntries :one
-- Whether an entry, an expense or revenue, is kept on the item (ProjectStructure.ItemHasEntriesAsync).
SELECT EXISTS (SELECT 1 FROM expense_details WHERE expense_details.item_id = sqlc.arg(item_id)
    UNION ALL SELECT 1 FROM revenue_details WHERE revenue_details.item_id = sqlc.arg(item_id));

-- name: SubgroupHasEntries :one
SELECT EXISTS (SELECT 1 FROM expense_details WHERE expense_details.subgroup_id = sqlc.arg(subgroup_id)
    UNION ALL SELECT 1 FROM revenue_details WHERE revenue_details.subgroup_id = sqlc.arg(subgroup_id));

-- name: ContractsOfItem :many
SELECT * FROM contracts WHERE item_id = ? ORDER BY sort_order, id;

-- name: PartnersInItem :many
-- The partners whose tables are in the item: every partner of its project when it is the project's capital item, none for any other item
-- (ProjectStructure.PartnersIn); a deleted partner included.
SELECT partners.* FROM partners JOIN items ON items.project_id = partners.project_id
WHERE items.id = ? AND items.type = 6 ORDER BY partners.sort_order, partners.id;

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

-- name: SaveItemColumnSet :exec
INSERT INTO item_column_sets (item_id, is_contracts, set_id) VALUES (?, ?, ?) ON CONFLICT (item_id, is_contracts) DO UPDATE SET set_id = excluded.set_id;

-- name: RemoveItemColumnSet :exec
DELETE FROM item_column_sets WHERE item_id = sqlc.arg(item_id) AND is_contracts = sqlc.arg(is_contracts);

-- name: SaveSubgroup :exec
INSERT INTO subgroups (id, item_id, name, sort_order) VALUES (?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order;

-- name: RemoveSubgroup :exec
DELETE FROM subgroups WHERE id = ?;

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

-- name: SetContractPlace :exec
UPDATE contracts SET sort_order = sqlc.arg(sort_order) WHERE id = sqlc.arg(id);

-- name: SetPartnerPlace :exec
UPDATE partners SET sort_order = sqlc.arg(sort_order) WHERE id = sqlc.arg(id);
