-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The app's line over every screen while the API cannot be reached, alone or with the time of the oldest copy shown since, and what a search on
-- the API says with no network, keeping the rows it showed (redix-app #93 R5, R7, R9).
INSERT INTO translation_keys (id, key, description) VALUES
    ('9709d6e0-bf13-47d3-bb0d-dbf62ffcd390', 'offline.noConnection', ''),
    ('5b78e095-13c4-44d7-80fb-ea286b913565', 'offline.lastUpdated', ''),
    ('99426391-36ee-46a0-9590-8fd909abca52', 'common.searchNeedsNetwork', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('6dc148e6-fb0c-499d-9b95-a6730a478c19', (SELECT id FROM translation_keys WHERE key = 'offline.noConnection'), 'ar', 'بدون شبكة'),
    ('7ec69fbc-0724-4ffe-aedf-ec6162c59ff3', (SELECT id FROM translation_keys WHERE key = 'offline.noConnection'), 'en', 'No connection'),
    ('d8f3665b-f419-46a1-81c2-a33b77ef1e86', (SELECT id FROM translation_keys WHERE key = 'offline.lastUpdated'), 'ar', 'بدون شبكة — آخر تحديث: {0}'),
    ('7bebb516-b991-4979-8d86-9633df8971eb', (SELECT id FROM translation_keys WHERE key = 'offline.lastUpdated'), 'en', 'No connection · last updated {0}'),
    ('61f03c03-9919-4743-9477-38c721e34373', (SELECT id FROM translation_keys WHERE key = 'common.searchNeedsNetwork'), 'ar', 'البحث يحتاج الشبكة'),
    ('6a058175-9572-49cb-9faf-c2feb4ff9a71', (SELECT id FROM translation_keys WHERE key = 'common.searchNeedsNetwork'), 'en', 'Searching needs the network');

-- +goose Down
SELECT 1;
