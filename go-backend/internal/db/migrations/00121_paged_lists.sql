-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The most rows one read of a list answers, whatever take asks: 50, on every paged list (the owner, 30 Dec 2026, redix-api #235 R4).
UPDATE config_values SET value = '50' WHERE key = 'pageMost';

-- The next page reads as the person scrolls, so the entries' Show more button goes, with its word (the owner, 30 Dec 2026, redix-api #235 R5).
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'entries.showMore');
DELETE FROM translation_keys WHERE key = 'entries.showMore';

-- +goose Down
SELECT 1;
