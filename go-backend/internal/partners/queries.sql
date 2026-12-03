-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: PartnerLogins :many
SELECT * FROM partner_users WHERE project_id = ?;

-- name: SavePartner :exec
INSERT INTO partners (id, project_id, name, sort_order, is_deleted) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, sort_order = excluded.sort_order, is_deleted = excluded.is_deleted;

-- name: SavePartnerLogin :exec
INSERT INTO partner_users (partner_id, project_id, user_id) VALUES (?, ?, ?) ON CONFLICT (partner_id) DO UPDATE SET user_id = excluded.user_id;

-- name: RemovePartnerLogin :exec
DELETE FROM partner_users WHERE partner_id = ?;

-- name: CapitalMovements :many
-- Every capital movement of the project, by its entry's status, with its partner and its account's name, '' for one that moves none: read from the movements, few as they are, each entry through its
-- key, where SQLite walked every entry of the project in order since migration 14 (#87; a project ten times qa's size: 17 ms to 3.7 ms).
SELECT capital_movement_details.partner_id, sqlc.embed(entries), COALESCE(accounts.name, '') AS account_name
FROM capital_movement_details CROSS JOIN entries ON entries.id = capital_movement_details.entry_id
LEFT JOIN entry_accounts ON entry_accounts.entry_id = entries.id LEFT JOIN accounts ON accounts.id = entry_accounts.account_id
WHERE entries.project_id = ? ORDER BY entries.entry_date DESC, entries.number DESC;
