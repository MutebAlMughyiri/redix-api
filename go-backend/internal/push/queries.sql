-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: KeepPushToken :exec
-- Keeps a phone's push token with its service and its app's language, in place of what the phone kept before; a token another device held is
-- moved here, the same phone signed in again (redix-api #53 G6).
INSERT OR REPLACE INTO push_tokens (device_id, service, token, language) VALUES (?, ?, ?, ?);
