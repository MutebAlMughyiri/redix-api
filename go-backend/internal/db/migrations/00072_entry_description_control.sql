-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- «وصف القيود» gets its control: «تعديل الوصف» on an opened entry, in the app and the web, gray without it (findings row 525; the owner,
-- 12 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('dcfd02e3-37e1-4ddb-8298-9f4f09f17663', 'entries.editDescription', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('e8a1729f-dafc-45c6-8c02-021bbc9fc183', (SELECT id FROM translation_keys WHERE key = 'entries.editDescription'), 'ar', 'تعديل الوصف'),
    ('f75fb621-7774-4268-a757-0d5eb3b29339', (SELECT id FROM translation_keys WHERE key = 'entries.editDescription'), 'en', 'Edit description');

-- +goose Down
SELECT 1;
