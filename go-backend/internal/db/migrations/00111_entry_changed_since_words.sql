-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A change made before its entry's last change, which the entry does not already hold, is refused in its own words, and so is a change that
-- carries no last change, sent by an app older than it (the owner, 28 Dec 2026).
INSERT INTO translation_keys (id, key, description) VALUES
    ('4d7138c1-eef4-447b-a27f-04ceca23ee7e', 'expenses.entryChangedSince', ''),
    ('47432824-1702-4f8f-a52e-2d1211699de1', 'expenses.appTooOld', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('29573b83-0163-44e9-a1e0-09333a80e39a', (SELECT id FROM translation_keys WHERE key = 'expenses.entryChangedSince'), 'ar', 'غيّر شخص آخر هذا القيد بعد أن فتحته، فلم يُطبَّق تعديلك. افتحه من جديد لترى ما تغيّر.'),
    ('8fb46cbb-86b3-4e98-8e26-939edab13e06', (SELECT id FROM translation_keys WHERE key = 'expenses.entryChangedSince'), 'en', 'Someone else changed this entry after you opened it, so your change was not applied. Open it again to see what changed.'),
    ('edfa12c6-a245-4fbd-8cf7-d06718ddadfc', (SELECT id FROM translation_keys WHERE key = 'expenses.appTooOld'), 'ar', 'هذا الإصدار من التطبيق لم يعد يعدّل القيود. حدّث التطبيق، أو أعد تحميل الصفحة على الويب، ثم عدّل القيد من جديد.'),
    ('cc79a7f2-13e6-4bcb-af90-a5b0d5ba083e', (SELECT id FROM translation_keys WHERE key = 'expenses.appTooOld'), 'en', 'This version of the app can no longer change entries. Update the app, or reload the page on the web, then change the entry again.');

-- +goose Down
SELECT 1;
