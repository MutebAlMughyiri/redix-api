-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Force update (redix-app #129, approved 11 Dec 2026): the lowest app build the instance serves, 0 for none, and where the update screen's
-- Update button sends the phone, empty until the instance names it. Both are public, and each instance sets its own through its settings file
-- (R2, R4). Then the update screen's four words (R8).
INSERT INTO config_values (id, key, value, is_public) VALUES
    ('d146ca99-eec8-4613-a369-b18e3dba7ebc', 'appMinimumBuild', '0', 1),
    ('2c040796-1844-4809-a2c4-b9b048cb5f27', 'appUpdateLink', '', 1);

INSERT INTO translation_keys (id, key, description) VALUES
    ('3a21f869-8cc0-4d2d-8102-6552dd1aed54', 'update.title', ''),
    ('7a46efec-111e-4863-bfda-a6f021c9fd7d', 'update.why', ''),
    ('22ec5998-8c30-40ef-814b-af337151e8fd', 'update.button', ''),
    ('4740eb00-ae68-4f87-a678-54138fb5b8e0', 'update.noLink', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('e798f6cf-9933-4153-8670-93012e17cfa5', (SELECT id FROM translation_keys WHERE key = 'update.title'), 'ar', 'حدّث REDIX'),
    ('bb861f8a-f4f0-432a-ac2f-f075631d2f10', (SELECT id FROM translation_keys WHERE key = 'update.title'), 'en', 'Update REDIX'),
    ('52ab3948-e27f-4d27-b3df-4384004817c4', (SELECT id FROM translation_keys WHERE key = 'update.why'), 'ar', 'هذا الإصدار لم يعد يعمل مع REDIX. حدّثه لتتابع، ولن يضيع شيء مما على هذا الجهاز.'),
    ('c7f6e4e9-7dad-4c4c-bff5-b5af82eeef49', (SELECT id FROM translation_keys WHERE key = 'update.why'), 'en', 'This version no longer works with REDIX. Update it to go on; nothing on this phone is lost.'),
    ('9ac590eb-2314-4a59-9503-020b7a34c234', (SELECT id FROM translation_keys WHERE key = 'update.button'), 'ar', 'تحديث'),
    ('36cf68cc-b70c-461e-82fc-cd16d08305ce', (SELECT id FROM translation_keys WHERE key = 'update.button'), 'en', 'Update'),
    ('14d9e7bf-626c-409f-bcdd-f549441dd769', (SELECT id FROM translation_keys WHERE key = 'update.noLink'), 'ar', 'رابط التحديث لم يُضبط بعد.'),
    ('ce19e0f5-c849-4762-8b2a-d9a5d16c81dc', (SELECT id FROM translation_keys WHERE key = 'update.noLink'), 'en', 'The update link is not set yet.');

-- +goose Down
SELECT 1;
