-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: HasUsers :one
-- Whether the database holds any user.
SELECT EXISTS (SELECT 1 FROM users) AS has_users;

-- name: AddSystemPermission :exec
INSERT INTO system_permissions (id, user_id, permission) VALUES (?, ?, ?);

-- name: UserWithID :one
SELECT * FROM users WHERE id = sqlc.arg(id);

-- name: DeviceWithRefreshToken :one
-- The device the refresh token is current or previous on (findings row 688).
SELECT * FROM devices WHERE refresh_token_hash = sqlc.arg(refresh_token_hash) OR previous_refresh_token_hash = sqlc.arg(refresh_token_hash);

-- name: DeviceWithID :one
SELECT * FROM devices WHERE id = sqlc.arg(id);

-- name: RenewDevice :exec
UPDATE devices SET refresh_token_hash = sqlc.arg(refresh_token_hash), previous_refresh_token_hash = sqlc.arg(previous_refresh_token_hash), refresh_expires_at = sqlc.arg(refresh_expires_at), last_seen_at = sqlc.arg(last_seen_at),
    uses_biometrics = sqlc.arg(uses_biometrics) WHERE id = sqlc.arg(id);

-- name: RevokeDevice :exec
UPDATE devices SET is_revoked = 1 WHERE id = sqlc.arg(id);

-- name: RevokeOtherDevices :exec
UPDATE devices SET is_revoked = 1 WHERE user_id = sqlc.arg(user_id) AND id <> sqlc.arg(kept_id);

-- name: DefaultProjectOf :many
SELECT project_id FROM user_default_projects WHERE user_id = sqlc.arg(user_id);

-- name: SetEmail :exec
-- A person's email; a new one unproven until a code reaches it, so another person's typing never proves it (redix-api #124 D11).
UPDATE users SET email_is_proven = CASE WHEN lower(email) = lower(sqlc.arg(email)) THEN email_is_proven ELSE 0 END, email = sqlc.arg(email)
WHERE id = sqlc.arg(id);

-- name: ProveEmail :exec
-- A person's email proven: a code to it or Google opened a session, or a code confirmed it (redix-api #124 R10, D11).
UPDATE users SET email_is_proven = 1 WHERE id = sqlc.arg(id);

-- name: SetLanguage :exec
-- The language a person last signed in with, their emails' (redix-api #124 D6).
UPDATE users SET language = sqlc.arg(language) WHERE id = sqlc.arg(id);

-- name: CountTry :execrows
-- Counts one try of a code, only while it has tries left, so two tries at once never both count as the last.
UPDATE sent_codes SET tries = tries + 1 WHERE id = sqlc.arg(id) AND tries < sqlc.arg(tries_allowed);

-- name: SpendCode :execrows
UPDATE sent_codes SET used_at = sqlc.arg(used_at) WHERE id = sqlc.arg(id) AND used_at = sqlc.arg(unused);

-- name: AddUser :exec
INSERT INTO users (id, display_name, mobile, created_at, email, telegram_chat) VALUES (?, ?, ?, ?, ?, ?);

-- name: AddDevice :exec
INSERT INTO devices (id, user_id, refresh_token_hash, refresh_expires_at, is_revoked, uses_biometrics, last_seen_at, install)
VALUES (?, ?, ?, ?, 0, 0, ?, ?);

-- name: UserWithEmail :one
-- The user whose email this is, in any case of its letters (redix-api #91 R7).
SELECT * FROM users WHERE email = sqlc.arg(email);

-- name: UserWithMobile :one
-- The user whose mobile this is (redix-api #190 R16); an empty mobile names nobody.
SELECT * FROM users WHERE mobile = sqlc.arg(mobile) AND mobile <> '';

-- name: UnlinkTelegram :exec
-- The Telegram chat its holder asked, by /stop, to receive nothing more from REDIX (findings row 566).
UPDATE users SET telegram_chat = 0 WHERE telegram_chat = sqlc.arg(chat) AND telegram_chat <> 0;

-- name: LinkTelegram :execrows
-- The Telegram chat whose holder shared their own number, linked to the account holding it (redix-api #215 R14); none holds it, nothing changes.
UPDATE users SET telegram_chat = sqlc.arg(chat) WHERE mobile = sqlc.arg(mobile) AND mobile <> '';

-- name: EmailTaken :one
SELECT EXISTS (SELECT 1 FROM users WHERE email = sqlc.arg(email) AND id <> sqlc.arg(user_id)) AS taken;

-- name: MobileTaken :one
SELECT EXISTS (SELECT 1 FROM users WHERE mobile = sqlc.arg(mobile) AND mobile <> '' AND id <> sqlc.arg(user_id)) AS taken;

-- name: AddCode :exec
INSERT INTO sent_codes (id, address, code_hash, asked_at, expires_at, tries, used_at) VALUES (?, ?, ?, ?, ?, 0, ?);

-- name: LastCode :many
-- The latest code of an address, the only one that may still be typed (redix-api #190 R6).
SELECT * FROM sent_codes WHERE address = sqlc.arg(address) ORDER BY id DESC LIMIT 1;

-- name: DeleteCodesBefore :exec
-- The codes asked before a moment, long expired.
DELETE FROM sent_codes WHERE asked_at < sqlc.arg(before_at);

-- name: AddGoogleCode :exec
INSERT INTO google_codes (code_hash, address, expires_at) VALUES (?, ?, ?);

-- name: TakeGoogleCode :one
-- The email a code was handed to the app for, the code gone as it is read, so it opens once (redix-api #188 R8).
DELETE FROM google_codes WHERE code_hash = sqlc.arg(code_hash) AND expires_at > sqlc.arg(now_at) RETURNING address;

-- name: DeleteGoogleCodesBefore :exec
-- The codes that ended before a moment.
DELETE FROM google_codes WHERE expires_at <= sqlc.arg(before_at);
