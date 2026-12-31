-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The app's home reads its next page of entries from a Show more button under them again, and scrolling it reads none, so what stands under the
-- entries can be reached (the owner, 31 Dec 2026); every other list still reads its next page as the person scrolls (redix-api #235 R5).
INSERT INTO translation_keys (id, key, description) VALUES
    ('973fbcfb-f0e7-43ac-a237-d4b321a8bbfe', 'entries.showMore', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('cf50f7db-6e07-406c-8b94-6c4d999fab71', (SELECT id FROM translation_keys WHERE key = 'entries.showMore'), 'ar', 'عرض المزيد'),
    ('ba42314a-43f4-4287-bb47-cbcadaa1e008', (SELECT id FROM translation_keys WHERE key = 'entries.showMore'), 'en', 'Show more');

-- The number of rows' hint names the home's button beside the lists that read on as you scroll.
UPDATE translations SET value = 'كم صفاً تعرضه كل قائمة أول ما تُفتح، وكم تضيف كلما مرّرت إلى آخرها أو ضغطت «عرض المزيد»؛ 50 على الأكثر.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRowsHint');
UPDATE translations SET value = 'How many rows each list shows when it opens, and how many it adds each time you scroll to its end or press Show more; 50 at most.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'sharedSettings.numberOfRowsHint');

-- +goose Down
SELECT 1;
