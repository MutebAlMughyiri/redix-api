-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: ContractsOf :many
-- A project's contracts, disabled ones included, each with its table, the name it shows - its item's name when it has none (R30) - and its
-- item's name.
SELECT sqlc.embed(contracts), sqlc.embed(item_tables), CAST(COALESCE(NULLIF(item_tables.name, ''), items.name) AS TEXT) AS name, items.name AS item_name
FROM contracts JOIN item_tables ON item_tables.id = contracts.id JOIN items ON items.id = item_tables.item_id
WHERE contracts.project_id = ? ORDER BY contracts.id;

-- name: ContractOf :one
-- A contract of the project with its table.
SELECT sqlc.embed(contracts), sqlc.embed(item_tables) FROM contracts JOIN item_tables ON item_tables.id = contracts.id
WHERE contracts.id = sqlc.arg(id) AND contracts.project_id = sqlc.arg(project_id);

-- name: ContractDocuments :many
-- The documents each contract of the project carries, in the order they were kept.
SELECT contract_attachments.contract_id, attachments.id, attachments.file_name, attachments.content_type, attachments.size_bytes
FROM contract_attachments JOIN attachments ON attachments.id = contract_attachments.attachment_id
WHERE attachments.project_id = ? ORDER BY attachments.id;

-- name: ContractMoney :many
-- What the ledger holds inside each of the contracts named, a JSON list of ids (ContractMoney, BR-04): its approved payments and those waiting,
-- inside the contract, leaving out the entry left_out, the one being changed. Each is read from its own entries, not from every entry of the
-- project (redix-api #232).
SELECT entry_tables.table_id, entries.status, CAST(SUM(entries.amount) AS INTEGER) AS total
FROM json_each(sqlc.arg(contracts)) AS named JOIN entry_tables ON entry_tables.table_id = named.value JOIN entries ON entries.id = entry_tables.entry_id
WHERE entries.kind = sqlc.arg(contractor_payment) AND entries.id <> sqlc.arg(left_out)
    AND entry_tables.is_outside_contract = 0 AND entries.status IN (sqlc.arg(pending_approval), sqlc.arg(approved))
GROUP BY entry_tables.table_id, entries.status;

-- name: AttachmentsInProject :many
-- Those of the attachments named, a JSON list of ids, that are the project's.
SELECT attachments.id FROM json_each(sqlc.arg(attachments)) AS named JOIN attachments ON attachments.id = named.value
WHERE attachments.project_id = sqlc.arg(project_id);

-- name: DocumentsOfContract :many
SELECT attachment_id FROM contract_attachments WHERE contract_id = ?;

-- name: AddContractDocument :exec
INSERT INTO contract_attachments (contract_id, attachment_id) VALUES (?, ?);

-- name: SaveContract :exec
INSERT INTO contracts (id, project_id, value, unit_price, quantity, notes, is_active) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET value = excluded.value, unit_price = excluded.unit_price, quantity = excluded.quantity, notes = excluded.notes,
    is_active = excluded.is_active;

-- name: RemoveContract :exec
DELETE FROM contracts WHERE id = ?;

-- name: RemoveContractDocument :exec
DELETE FROM contract_attachments WHERE contract_id = sqlc.arg(contract_id) AND attachment_id = sqlc.arg(attachment_id);
