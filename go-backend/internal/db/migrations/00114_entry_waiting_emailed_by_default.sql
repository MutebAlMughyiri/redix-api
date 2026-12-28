-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The email of an entry waiting for a decision, kind 0, is on for whoever never chose, a default that can be switched back once prod has its
-- push keys (the owner, 28 Dec 2026). A choice is kept only where it differs from its kind's default, so whoever turned it off had no row:
-- their last change to it in History becomes their choice, off, and they keep it off. A choice of on, now the default, is no longer kept.
INSERT INTO email_choices (user_id, kind, by_email)
SELECT DISTINCT history.record_id, 0, 0
FROM history
WHERE history.table_name = 'Users' AND json_type(history.after, '$.Email_entrySubmitted') = 'false'
    AND history.id = (SELECT MAX(latest.id) FROM history AS latest
        WHERE latest.table_name = 'Users' AND latest.record_id = history.record_id AND json_type(latest.after, '$.Email_entrySubmitted') IS NOT NULL)
    AND EXISTS (SELECT 1 FROM users WHERE users.id = history.record_id)
    AND NOT EXISTS (SELECT 1 FROM email_choices WHERE email_choices.user_id = history.record_id AND email_choices.kind = 0);
DELETE FROM email_choices WHERE kind = 0 AND by_email = 1;

-- +goose Down
SELECT 1;
