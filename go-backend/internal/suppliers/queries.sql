-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: SuppliersIn :many
-- A project's suppliers by name, disabled ones included.
SELECT * FROM suppliers WHERE project_id = sqlc.arg(project_id) ORDER BY name COLLATE names, id;

-- name: SuppliersOf :many
-- A project's suppliers by name, disabled ones included, each with how many of user_id's entries name it, which only the search orders by: the
-- list, the project file and a new supplier's answer read SuppliersIn and count nothing (redix-api #232).
SELECT sqlc.embed(suppliers),
    (SELECT count(*) FROM entry_suppliers JOIN entries ON entries.id = entry_suppliers.entry_id
     WHERE entry_suppliers.supplier_id = suppliers.id AND entries.created_by_user_id = sqlc.arg(user_id)) AS times_used
FROM suppliers
WHERE suppliers.project_id = sqlc.arg(project_id)
ORDER BY suppliers.name COLLATE names, suppliers.id;

-- name: EntriesHoldingSupplier :many
-- The entries of a project naming supplier_id, but removed ones, each with its table and who entered it: whether a person sees one.
SELECT entries.status, entries.created_by_user_id, entry_tables.table_id
FROM entry_suppliers
JOIN entries ON entries.id = entry_suppliers.entry_id
JOIN entry_tables ON entry_tables.entry_id = entries.id
WHERE entry_suppliers.supplier_id = sqlc.arg(supplier_id) AND entries.project_id = sqlc.arg(project_id) AND entries.status <> sqlc.arg(removed);

-- name: SupplierOf :one
SELECT * FROM suppliers WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: SaveSupplier :exec
INSERT INTO suppliers (id, project_id, name, normalized_name, vat_number, mobile, status, is_active, is_general_cash, created_by_user_id)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, normalized_name = excluded.normalized_name, vat_number = excluded.vat_number,
    mobile = excluded.mobile, status = excluded.status, is_active = excluded.is_active;
