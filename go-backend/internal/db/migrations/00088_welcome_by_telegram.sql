-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The welcome to a project, by its own email and on Telegram (redix-api #219): the welcome email's two templates at the mail provider, rows the
-- instance's own as the notice's are (R14); the Telegram message's words (R2, R4); the welcome's words reworded (R4); and the bot's first answer
-- naming the welcome (findings row 566).
INSERT INTO config_values (id, key, value) VALUES
    ('4c8d784d-30e5-461c-a185-4288ea097fb6', 'Email__Templates__Welcome__ar', 'welcome-ar'),
    ('39352f0f-3161-4b25-bd51-e538e854e79c', 'Email__Templates__Welcome__en', 'welcome-en');

INSERT INTO translation_keys (id, key, description) VALUES
    ('f7987295-de00-4c97-813f-0b897df91936', 'notifications.addedToProjectTelegram', ''),
    ('b1e021f3-94cc-4751-bc11-0688af08df71', 'notifications.buttonsBelow', ''),
    ('ec163bb3-5cbb-4e97-9395-20407bf22633', 'notifications.openOnWeb', ''),
    ('800ff2f1-da78-41f8-9e89-29b5a0fa7eff', 'notifications.iphoneApp', ''),
    ('a0eaf5ec-a8e0-4d2f-99d0-8a894ab3c8a6', 'notifications.androidApp', ''),
    ('4af1f733-3972-43b9-ae88-4e45b650ea6f', 'notifications.huaweiApp', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('4334d22d-7a9d-451a-b9cf-bf2e6c780920', (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProjectTelegram'), 'ar', 'أُضفت إلى مشروع «{0}» في REDIX. ستجده في قائمة مشاريعك عند دخولك.'),
    ('35ee6be4-66c8-410e-bb54-9ef2bb6e6e84', (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProjectTelegram'), 'en', 'You were added to the project "{0}" in REDIX. You will find it in your list of projects when you sign in.'),
    ('d5dda446-fbd3-4971-8eef-124739b632b3', (SELECT id FROM translation_keys WHERE key = 'notifications.buttonsBelow'), 'ar', 'حمّل التطبيق أو افتح REDIX على الويب من الأزرار أدناه.'),
    ('7a94f116-5893-4640-a22e-a881f891be66', (SELECT id FROM translation_keys WHERE key = 'notifications.buttonsBelow'), 'en', 'Get the app, or open REDIX on the web, from the buttons below.'),
    ('b82b44fc-6262-4b91-828a-5e00da1a98e2', (SELECT id FROM translation_keys WHERE key = 'notifications.openOnWeb'), 'ar', 'فتح REDIX على الويب'),
    ('26e4c697-52a5-49f4-bc45-52333bdc0674', (SELECT id FROM translation_keys WHERE key = 'notifications.openOnWeb'), 'en', 'Open REDIX on the web'),
    ('4ee71396-ba82-44e1-8c5a-03378487b7ff', (SELECT id FROM translation_keys WHERE key = 'notifications.iphoneApp'), 'ar', 'تطبيق الآيفون'),
    ('76f7216d-31de-437e-a71b-1016b8ef7f64', (SELECT id FROM translation_keys WHERE key = 'notifications.iphoneApp'), 'en', 'iPhone app'),
    ('8cc11988-623c-40e0-a2bc-b2190982330e', (SELECT id FROM translation_keys WHERE key = 'notifications.androidApp'), 'ar', 'تطبيق أندرويد'),
    ('0cd1ff93-e9ab-4e86-9f3c-a3bcad1774f9', (SELECT id FROM translation_keys WHERE key = 'notifications.androidApp'), 'en', 'Android app'),
    ('30c2f075-9cf6-42a0-adb5-53d299bbd86a', (SELECT id FROM translation_keys WHERE key = 'notifications.huaweiApp'), 'ar', 'تطبيق هواوي'),
    ('e937cd72-e4ff-46be-a1b8-26ff4d374a13', (SELECT id FROM translation_keys WHERE key = 'notifications.huaweiApp'), 'en', 'Huawei app');

UPDATE translations SET value = 'أُضفت إلى هذا المشروع في REDIX. ادخل بهذا البريد الإلكتروني، وسيصلك رمز الدخول عليه. ستجد المشروع في قائمة مشاريعك.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject');
UPDATE translations SET value = 'You were added to this project in REDIX. Sign in with this email address, and your sign-in code will be sent to it. You will find the project in your list of projects.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject');

-- As Telegram's terms ask (findings row 566), the bot's first answer says the welcome comes there too.
UPDATE translations SET value = 'اضغط «شارك رقمي» لربط هذه المحادثة بحسابك في REDIX. يحفظ REDIX رقمك وهذه المحادثة فقط ليرسل إليك رموز الدخول هنا، ويخبرك حين تُضاف إلى مشروع. لإلغاء الربط في أي وقت أرسل /stop.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'telegram.start');
UPDATE translations SET value = 'Tap Share my number to link this chat to your REDIX account. REDIX keeps your number and this chat only to send your sign-in codes here and to tell you when you are added to a project. To unlink at any time, send /stop.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'telegram.start');

-- +goose Down
SELECT 1;
