-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Each person's number of rows: how many rows every list answered a page at a time reads for them when no take is sent, in the app and on the
-- web, 10 until they change it in Settings, pageMost at most (the owner, 30 Dec 2026, redix-api #235 R8 to R11).
ALTER TABLE users ADD COLUMN number_of_rows INTEGER NOT NULL DEFAULT 10 CHECK (number_of_rows > 0);

-- pageSize gave everyone one page; each person's number of rows takes its place (R9).
DELETE FROM config_values WHERE key = 'pageSize';

-- The home's entries shown becomes the number of rows of every list, named for it (R8).
UPDATE translation_keys SET key = 'sharedSettings.numberOfRows' WHERE key = 'sharedSettings.entriesShown';
UPDATE translation_keys SET key = 'sharedSettings.numberOfRowsHint' WHERE key = 'sharedSettings.entriesShownHint';
UPDATE translations SET value = 'عدد الصفوف'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRows');
UPDATE translations SET value = 'Number of rows'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRows');
UPDATE translations SET value = 'كم صفاً تعرضه كل قائمة أول ما تُفتح، وكم تضيف كلما مرّرت إلى آخرها؛ 50 على الأكثر.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRowsHint');
UPDATE translations SET value = 'How many rows each list shows when it opens, and how many it adds as you scroll to its end; 50 at most.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRowsHint');

-- A number of rows that is no whole number above zero is refused with its reason, in the app, on the web and by the API (R10).
INSERT INTO translation_keys (id, key, description) VALUES
    ('ad038f79-4e00-4287-adac-4b54a246bf7d', 'users.invalidNumberOfRows', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('3afcf933-3bec-4ab2-b4f1-6e6836f1bd2a', (SELECT id FROM translation_keys WHERE key = 'users.invalidNumberOfRows'), 'ar', 'اكتب عدداً صحيحاً أكبر من صفر.'),
    ('0bc18651-8030-46bc-85a9-f63f26086dad', (SELECT id FROM translation_keys WHERE key = 'users.invalidNumberOfRows'), 'en', 'Type a whole number above zero.');

-- +goose Down
SELECT 1;
