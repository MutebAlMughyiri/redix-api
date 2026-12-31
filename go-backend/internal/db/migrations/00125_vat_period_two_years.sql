-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A VAT statement's period runs two years at most, and invalidPeriod refuses a longer one too, so its words name both (the owner, 31 Dec 2026,
-- redix-api #225 row 689).
UPDATE translations SET value = 'تنتهي الفترة قبل أن تبدأ، أو تزيد على سنتين.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.invalidPeriod');
UPDATE translations SET value = 'The period ends before it starts, or runs longer than two years.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'reports.invalidPeriod');

-- +goose Down
SELECT 1;
