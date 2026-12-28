-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The welcome says only that its person was added, in the bell and on the phone; its long text, which tells a newcomer how to sign in, moves to
-- notifications.addedToProjectEmail, the email's alone (the owner, 28 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('32b6af28-8025-4ae3-8893-92c01da5b343', 'notifications.addedToProjectEmail', '');
INSERT INTO translations (id, translation_key_id, language, value)
SELECT CASE translations.language WHEN 'ar' THEN '05006a95-c431-4835-9cfa-4e40e7284317' ELSE 'ebfa9c5d-6f0c-446c-9662-97322dd4362c' END,
    (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProjectEmail'), translations.language, translations.value
FROM translations WHERE translations.translation_key_id = (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject');
UPDATE translations SET value = 'أُضفت إلى هذا المشروع'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject');
UPDATE translations SET value = 'You were added to this project'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject');

-- +goose Down
SELECT 1;
