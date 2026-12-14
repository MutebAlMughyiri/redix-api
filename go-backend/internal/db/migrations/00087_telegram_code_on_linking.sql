-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A number shared with REDIX's bot is answered with a sign-in code at once (findings row 565, the owner, 14 Dec 2026): the word that sent the
-- person back for one goes, and the code page's first-time hint says the code arrives in Telegram. As Telegram's terms for bots ask, the bot says
-- what the number and the chat are kept for and how to unlink, and /stop unlinks (findings row 566).
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'telegram.linked');
DELETE FROM translation_keys WHERE key = 'telegram.linked';

UPDATE translations SET value = 'أول مرة؟ افتح بوت REDIX في تيليجرام، واضغط «ابدأ» ثم «شارك رقمي»، وسيصلك رمز الدخول هناك.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.telegramFirstTime');
UPDATE translations SET value = 'First time? Open REDIX''s bot in Telegram, tap Start, then Share my number, and your sign-in code arrives there.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.telegramFirstTime');

UPDATE translations SET value = 'اضغط «شارك رقمي» لربط هذه المحادثة بحسابك في REDIX. يحفظ REDIX رقمك وهذه المحادثة فقط ليرسل إليك رموز الدخول هنا. لإلغاء الربط في أي وقت أرسل /stop.'
WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'telegram.start');
UPDATE translations SET value = 'Tap Share my number to link this chat to your REDIX account. REDIX keeps your number and this chat only to send your sign-in codes here. To unlink at any time, send /stop.'
WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'telegram.start');

INSERT INTO translation_keys (id, key, description) VALUES ('083ec027-15f7-4204-b890-2a0d1f8376e6', 'telegram.stopped', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('d736026c-f0bd-4f86-9589-39243b7d73b4', (SELECT id FROM translation_keys WHERE key = 'telegram.stopped'), 'ar', 'أُلغي ربط هذه المحادثة بحسابك في REDIX، ولن تصلك منه رموز هنا. لربطها مجددًا اضغط «شارك رقمي».'),
    ('ba743465-2409-4654-9f3f-51b49a381674', (SELECT id FROM translation_keys WHERE key = 'telegram.stopped'), 'en', 'This chat is no longer linked to your REDIX account, and no codes will reach you here. To link it again, tap Share my number.');

-- +goose Down
SELECT 1;
