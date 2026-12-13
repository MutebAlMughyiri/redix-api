-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The day's withdrawals told at each person's time (redix-api #121): on the person, whether they are told and the minute of the day, 0 to 1439, in
-- each project's zone, on and at midnight until they choose (D2, D5); the bell's new kind; and the day a day's notice is about, as
-- notification_entries keeps the entry another kind is about (D7).
ALTER TABLE users ADD COLUMN daily_notice_is_on INTEGER CHECK (daily_notice_is_on IN (0, 1)) NOT NULL DEFAULT 1;
ALTER TABLE users ADD COLUMN daily_notice_minute INTEGER CHECK (daily_notice_minute BETWEEN 0 AND 1439) NOT NULL DEFAULT 0;

INSERT INTO lk_notification_kind (id, name) VALUES (11, 'DayWithdrawals');

CREATE TABLE notification_days (
    notification_id TEXT NOT NULL,
    day TEXT CHECK (length(day) = 10) NOT NULL,
    PRIMARY KEY (notification_id),
    FOREIGN KEY (notification_id) REFERENCES notifications (id) ON DELETE CASCADE
) STRICT;

-- The bell's words, the setting's, and the Entries search's second period, «تاريخ الإدخال» (D8, D9).
INSERT INTO translation_keys (id, key, description) VALUES
    ('10e9b100-5e36-4f90-b076-8f7a0bebca76', 'notifications.dayWithdrawals', ''),
    ('0597db12-dbd1-4420-aa7f-c7937f5ca02b', 'dailyNotice.title', ''),
    ('8a56b1f3-7e28-4cb2-af5a-b977e3ef75e4', 'dailyNotice.explain', ''),
    ('ab0f7da4-bf07-43eb-b1b5-fb6209aa5aab', 'dailyNotice.on', ''),
    ('984b9e2c-01e1-482b-a693-e000fe886411', 'dailyNotice.off', ''),
    ('a438e58d-bf44-44ea-a602-c5b9cbf963e2', 'dailyNotice.at', ''),
    ('1828898a-03fb-4650-b32c-b2f4f6acc276', 'dailyNotice.line', ''),
    ('58afd18a-7763-4fe8-b491-e09bf29dcd95', 'dailyNotice.invalidTime', ''),
    ('8f6d2c46-d7bb-48fd-9e63-156a42af07f7', 'entries.enteredOn', ''),
    ('1de61580-d11f-45a9-b3cb-ff55572f03d0', 'dailyNotice.save', ''),
    ('18b767d9-121b-4291-9ab9-8ee83ebfd4f1', 'dailyNotice.loadFailed', ''),
    ('85f92d0e-78aa-455f-bd64-f5a85728ff98', 'dailyNotice.noConnection', ''),
    ('b20d1c21-7773-4788-a8c9-50470f6f869a', 'dailyNotice.refused', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('90e41960-9510-47b3-be60-36d49a7d3625', (SELECT id FROM translation_keys WHERE key = 'notifications.dayWithdrawals'), 'ar', 'سحوبات اليوم جاهزة لمراجعتك'),
    ('eace7137-4e31-4bba-ad9d-b534a7ad04c9', (SELECT id FROM translation_keys WHERE key = 'notifications.dayWithdrawals'), 'en', 'The day''s withdrawals are ready for your review'),
    ('93f73b3d-3fdc-44ae-ae75-72cc8d7fd476', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.title'), 'ar', 'تنبيه سحوبات اليوم'),
    ('8af4e5af-be51-4e39-a9ba-df0d86f5b234', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.title'), 'en', 'The day''s withdrawals notice'),
    ('e1154b88-96e9-4e68-b845-6a1a80c0ab0a', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.explain'), 'ar', 'يصلك كل يوم في الوقت الذي تختاره، إن سُجّلت في يومك قيود سحب تراها، لتراجعها فلا يُنسى قيد.'),
    ('b4f097c7-ab27-44c9-9757-c7091bb1f4ea', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.explain'), 'en', 'It reaches you every day at the time you choose, when withdrawals you can see were entered that day, so no entry is forgotten.'),
    ('9f0717cd-d8ad-4c82-8e8e-4eb9e4c6c85c', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.on'), 'ar', 'مفعّل'),
    ('72aaa694-6faa-45d5-9d79-8d6cfd0d4b79', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.on'), 'en', 'On'),
    ('3a9d47ee-c50f-483d-bcef-9cc5ad8c2568', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.off'), 'ar', 'متوقف'),
    ('149fef09-2cc0-49c7-99f0-d4d3917a0b55', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.off'), 'en', 'Off'),
    ('30d0e52e-2d3e-425e-862a-966a0ec10814', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.at'), 'ar', 'الوقت'),
    ('44d59b03-0c79-4d6c-b195-4e0d92cff098', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.at'), 'en', 'Time'),
    ('95c3eff2-e3a6-44af-b7df-f00246160bb6', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.line'), 'ar', '{0} يوميًا'),
    ('00825c43-2e4a-41f9-bfb0-f1cb1afd4032', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.line'), 'en', 'Daily at {0}'),
    ('b8fb0fa1-e621-459a-b24b-ce5f2a37f20f', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.invalidTime'), 'ar', 'اختر وقتًا صحيحًا.'),
    ('2c68dc96-8554-411e-8945-49f6ba28c43e', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.invalidTime'), 'en', 'Choose a valid time.'),
    ('a1faa281-3a7d-4a2a-b920-56ac630fde9c', (SELECT id FROM translation_keys WHERE key = 'entries.enteredOn'), 'ar', 'تاريخ الإدخال'),
    ('b43a994c-06c8-4786-9b6a-0b8f5627d975', (SELECT id FROM translation_keys WHERE key = 'entries.enteredOn'), 'en', 'Entered on'),
    ('7def35bd-d68a-4172-8e5f-34184501dee2', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.save'), 'ar', 'حفظ'),
    ('8b62ad82-4b3c-4fb3-a03d-150e7b3db786', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.save'), 'en', 'Save'),
    ('7a64b2f1-3fc3-4663-a0ae-2a487019f3df', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.loadFailed'), 'ar', 'تعذّرت قراءة تنبيه سحوبات اليوم. تحقق من الشبكة وحاول مرة أخرى.'),
    ('3d8f1e6a-dce9-4ac0-930a-651decf094b9', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.loadFailed'), 'en', 'Could not read the day''s withdrawals notice. Check the network and try again.'),
    ('36916a81-e1ff-48f8-8b81-b27295cad20c', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.noConnection'), 'ar', 'لا يوجد اتصال بالخادم. حاول مرة أخرى.'),
    ('b805a82e-d352-4101-81a0-c5b9e328e0c3', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.noConnection'), 'en', 'No connection to the server. Try again.'),
    ('de3dcd1e-c256-4b3e-bd35-4f9c360157d1', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.refused'), 'ar', 'رُفض هذا التغيير.'),
    ('c11e9a96-d7a0-41f5-987b-5ae89df69eb0', (SELECT id FROM translation_keys WHERE key = 'dailyNotice.refused'), 'en', 'This change was refused.');

-- +goose Down
SELECT 1;
