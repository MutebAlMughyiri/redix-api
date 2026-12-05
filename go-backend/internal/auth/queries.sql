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
SELECT * FROM devices WHERE refresh_token_hash = sqlc.arg(refresh_token_hash);

-- name: DeviceWithID :one
SELECT * FROM devices WHERE id = sqlc.arg(id);

-- name: RenewDevice :exec
UPDATE devices SET refresh_token_hash = sqlc.arg(refresh_token_hash), refresh_expires_at = sqlc.arg(refresh_expires_at), last_seen_at = sqlc.arg(last_seen_at),
    uses_biometrics = sqlc.arg(uses_biometrics) WHERE id = sqlc.arg(id);

-- name: RevokeDevice :exec
UPDATE devices SET is_revoked = 1 WHERE id = sqlc.arg(id);

-- name: RevokeOtherDevices :exec
UPDATE devices SET is_revoked = 1 WHERE user_id = sqlc.arg(user_id) AND id <> sqlc.arg(kept_id);

-- name: DefaultProjectOf :many
SELECT project_id FROM user_default_projects WHERE user_id = sqlc.arg(user_id);

-- name: SetEmail :exec
UPDATE users SET email = sqlc.arg(email) WHERE id = sqlc.arg(id);

-- name: CountTry :execrows
-- Counts one try of a code, only while it has tries left, so two tries at once never both count as the last.
UPDATE email_codes SET tries = tries + 1 WHERE id = sqlc.arg(id) AND tries < sqlc.arg(tries_allowed);

-- name: SpendCode :execrows
UPDATE email_codes SET used_at = sqlc.arg(used_at) WHERE id = sqlc.arg(id) AND used_at = sqlc.arg(unused);

-- name: AddUser :exec
INSERT INTO users (id, display_name, mobile, created_at, email) VALUES (?, ?, ?, ?, ?);

-- name: AddDevice :exec
INSERT INTO devices (id, user_id, refresh_token_hash, refresh_expires_at, is_revoked, uses_biometrics, last_seen_at, install)
VALUES (?, ?, ?, ?, 0, 0, ?, ?);

-- name: UserWithEmail :one
-- The user whose email this is, in any case of its letters (redix-api #91 R7).
SELECT * FROM users WHERE email = sqlc.arg(email);

-- name: UserWithMobile :one
-- The user whose mobile this is (redix-api #190 R16); an empty mobile names nobody.
SELECT * FROM users WHERE mobile = sqlc.arg(mobile) AND mobile <> '';

-- name: EmailTaken :one
SELECT EXISTS (SELECT 1 FROM users WHERE email = sqlc.arg(email) AND id <> sqlc.arg(user_id)) AS taken;

-- name: MobileTaken :one
SELECT EXISTS (SELECT 1 FROM users WHERE mobile = sqlc.arg(mobile) AND mobile <> '' AND id <> sqlc.arg(user_id)) AS taken;

-- name: AddCode :exec
INSERT INTO email_codes (id, login, address, install, is_newcomers, code_hash, asked_at, expires_at, tries, used_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0, ?);

-- name: LastCode :many
-- The latest code of an address, the only one that may still be typed (redix-api #190 B1).
SELECT * FROM email_codes WHERE address = sqlc.arg(address) ORDER BY id DESC LIMIT 1;

-- name: CodesSince :one
-- How many codes an address asked for since a moment (redix-api #190 B2).
SELECT count(*) FROM email_codes WHERE address = sqlc.arg(address) AND asked_at > sqlc.arg(since_at);

-- name: NewcomerCodesSince :one
-- How many codes went to addresses no account held since a moment (redix-api #190 B4).
SELECT count(*) FROM email_codes WHERE is_newcomers = 1 AND asked_at >= sqlc.arg(since_at);

-- name: OtherLoginsSince :one
-- How many logins other than this one an install asked codes for since a moment (redix-api #190 B7).
SELECT count(DISTINCT login) FROM email_codes WHERE install = sqlc.arg(install) AND login <> sqlc.arg(login) AND asked_at > sqlc.arg(since_at);

-- name: DeleteCodesBefore :exec
-- The codes asked before a moment, which no rule counts any more.
DELETE FROM email_codes WHERE asked_at < sqlc.arg(before_at);

-- name: InstallIsBlocked :one
SELECT EXISTS (SELECT 1 FROM blocked_installs WHERE install = sqlc.arg(install) AND ends_at > sqlc.arg(now_at)) AS is_blocked;

-- name: BlockInstall :exec
INSERT INTO blocked_installs (install, ends_at) VALUES (?, ?) ON CONFLICT (install) DO UPDATE SET ends_at = excluded.ends_at;

-- name: AddGoogleCode :exec
INSERT INTO google_codes (code_hash, address, expires_at) VALUES (?, ?, ?);

-- name: TakeGoogleCode :one
-- The email a code was handed to the app for, the code gone as it is read, so it opens once (redix-api #188 R8).
DELETE FROM google_codes WHERE code_hash = sqlc.arg(code_hash) AND expires_at > sqlc.arg(now_at) RETURNING address;

-- name: DeleteGoogleCodesBefore :exec
-- The codes that ended before a moment.
DELETE FROM google_codes WHERE expires_at <= sqlc.arg(before_at);
