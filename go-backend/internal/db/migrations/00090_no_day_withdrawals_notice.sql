-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The day's withdrawals notice goes completely (the owner, 16 Dec 2026, redix-api #121): what the bell told of it, its email choices, the day each
-- told of, its setting on the person, its words, and the Entries search's second period, which only its tap opened. The welcome takes the number the
-- kind leaves, the kinds being numbered without a gap, as notifications.Kind counts them.
PRAGMA defer_foreign_keys = ON;
DROP TABLE notification_days;
DELETE FROM notifications WHERE kind = 11;
DELETE FROM email_choices WHERE kind = 11;
DELETE FROM lk_notification_kind WHERE id = 11;
UPDATE lk_notification_kind SET id = 11 WHERE id = 12;
UPDATE notifications SET kind = 11 WHERE kind = 12;
UPDATE email_choices SET kind = 11 WHERE kind = 12;
ALTER TABLE users DROP COLUMN daily_notice_is_on;
ALTER TABLE users DROP COLUMN daily_notice_minute;
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys
    WHERE key LIKE 'dailyNotice.%' OR key IN ('notifications.dayWithdrawals', 'entries.enteredOn'));
DELETE FROM translation_keys WHERE key LIKE 'dailyNotice.%' OR key IN ('notifications.dayWithdrawals', 'entries.enteredOn');

-- +goose Down
SELECT 1;
