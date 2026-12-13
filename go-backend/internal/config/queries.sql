-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: Values :many
-- Every setting, by its key: the server's own readers' (redix-api #186 R1).
SELECT key, value FROM config_values;

-- name: PublicValues :many
-- The settings the app may read, by key: GET /config answers these alone (#186 R3).
SELECT key, value FROM config_values WHERE is_public = 1;

-- name: SaveValue :exec
-- Keeps a setting's value, adding it hidden when it is new and leaving whether a kept one is public as it is (#186 R4, R6).
INSERT INTO config_values (id, key, value) VALUES (sqlc.arg(id), sqlc.arg(key), sqlc.arg(value))
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: ValueNamed :one
-- One setting, by its key: the VAT rate's row, which a change of it records its History line on (redix-api #198 R2).
SELECT * FROM config_values WHERE key = sqlc.arg(key);

-- name: ValueHistory :many
-- A setting's changes, newest first, each with the name of who made it: the server's own, so no project's (#198 R9).
SELECT history.id, history.at, users.display_name, history.before, history.after FROM history JOIN users ON users.id = history.user_id
WHERE history.project_id = sqlc.arg(project_id) AND history.record_id = (SELECT id FROM config_values WHERE key = sqlc.arg(key))
ORDER BY history.id DESC;
