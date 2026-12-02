-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: WordsOf :many
-- The subject and body words of one email, in one language.
SELECT translation_keys.key, translations.value
FROM translation_keys JOIN translations ON translations.translation_key_id = translation_keys.id
WHERE translations.language = sqlc.arg(language) AND translation_keys.key IN (sqlc.arg(subject_key), sqlc.arg(body_key));

-- name: EmailsSentOn :many
-- How many emails left on a day, nothing for a day none did (redix-api #190 B5).
SELECT count FROM emails_sent WHERE day = sqlc.arg(day);

-- name: StartEmailsDay :exec
INSERT INTO emails_sent (day, count) VALUES (?, 0) ON CONFLICT (day) DO NOTHING;

-- name: CountEmail :execrows
-- Counts one more email of a day, only while it has had fewer than the day's limit (redix-api #190 B5, D8).
UPDATE emails_sent SET count = count + 1 WHERE day = sqlc.arg(day) AND count < sqlc.arg(daily_limit);
