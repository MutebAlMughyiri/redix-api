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
