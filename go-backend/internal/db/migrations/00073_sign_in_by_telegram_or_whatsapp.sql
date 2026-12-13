-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- Sign in by mobile with the code on Telegram or WhatsApp (redix-api #215). A user's Telegram chat, 0 while none is linked (R1, R14); every mobile
-- in its international form, a local 05XXXXXXXX being Saudi Arabia's, since Telegram and WhatsApp give that form (R15, D12); and the words.
ALTER TABLE users ADD COLUMN telegram_chat INTEGER NOT NULL DEFAULT 0;

-- One number names one account: a local number whose international form another account already holds is cleared first (ix_users_mobile).
UPDATE users SET mobile = ''
WHERE mobile GLOB '05[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]' AND '+966' || substr(mobile, 2) IN (SELECT mobile FROM users);
UPDATE users SET mobile = '+966' || substr(mobile, 2) WHERE mobile GLOB '05[0-9][0-9][0-9][0-9][0-9][0-9][0-9][0-9]';

INSERT INTO translation_keys (id, key, description) VALUES
    ('a74d8eab-cef5-456d-8509-0c1238555be0', 'signIn.chooseChannel', ''),
    ('4bdfbad1-18c7-4081-87b3-1f9fcc5d72fe', 'signIn.byTelegram', ''),
    ('f27249f1-2e1f-4174-8b7a-164b9197c855', 'signIn.byWhatsApp', ''),
    ('07782049-3927-402d-85fd-43ee61a5597f', 'signIn.codeSentToTelegram', ''),
    ('4ac18669-e3d5-48f2-8672-fce99a7575b9', 'signIn.telegramFirstTime', ''),
    ('64fd8fc2-bcea-4856-b623-fd8103a97a90', 'signIn.openTelegram', ''),
    ('87a0eaa9-6a10-4686-9e47-86510efdc4a7', 'signIn.codeByWhatsApp', ''),
    ('6c5a3b08-704a-4025-95c3-844c15914d2f', 'signIn.openWhatsApp', ''),
    ('37cff144-0cb4-4973-8fd7-d1fbd31de41e', 'signIn.whatsAppMessage', ''),
    ('9e874fca-73e9-4b29-a4b2-65d1b9dc17ae', 'signIn.orEmail', ''),
    ('c45e3524-182e-4ef8-a7e4-46b8101eba58', 'signIn.codeMessage', ''),
    ('b947904b-fb90-4bca-bb3b-402e6d02e141', 'signIn.noAccountForNumber', ''),
    ('83dc6530-8d86-4f42-8f37-d6ac14dad006', 'telegram.start', ''),
    ('ad9309f1-0a37-40b9-bcf1-23af10c54ac2', 'telegram.shareNumber', ''),
    ('75d1a637-aee4-4898-8700-0e694652f435', 'telegram.linked', ''),
    ('e7366812-d290-4f35-8c5f-64a6d59f032b', 'telegram.shareYourOwn', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('31f5681e-726d-409d-98cc-6aac4cfdd395', (SELECT id FROM translation_keys WHERE key = 'signIn.chooseChannel'), 'ar', 'أين نرسل الرمز؟'),
    ('c8845e6d-7dfa-4d34-9c46-e82fd7af037e', (SELECT id FROM translation_keys WHERE key = 'signIn.chooseChannel'), 'en', 'Where should we send the code?'),
    ('f0c16996-bd4b-4de6-9c41-23dd0de2fd69', (SELECT id FROM translation_keys WHERE key = 'signIn.byTelegram'), 'ar', 'تيليجرام'),
    ('768431d3-ef78-4bb0-be29-464085586381', (SELECT id FROM translation_keys WHERE key = 'signIn.byTelegram'), 'en', 'Telegram'),
    ('67aaebc9-6769-43ae-a3b2-6ce0e7b7700f', (SELECT id FROM translation_keys WHERE key = 'signIn.byWhatsApp'), 'ar', 'واتساب'),
    ('7bc6c992-8322-4334-a6f1-3d1b0a4a4371', (SELECT id FROM translation_keys WHERE key = 'signIn.byWhatsApp'), 'en', 'WhatsApp'),
    ('71ae1a16-fde2-43da-b901-af084c41d0cf', (SELECT id FROM translation_keys WHERE key = 'signIn.codeSentToTelegram'), 'ar', 'أرسلنا الرمز إلى تيليجرام صاحب هذا الرقم إن كان مربوطًا بحساب. يعمل مرة واحدة خلال دقيقتين.'),
    ('18c46c0b-d35e-41ab-86ff-47e1a0e1dfea', (SELECT id FROM translation_keys WHERE key = 'signIn.codeSentToTelegram'), 'en', 'We sent the code to this number''s Telegram, if it is linked to an account. It works once within 2 minutes.'),
    ('84ddf0a8-312f-415f-b6ba-d55aa97a0430', (SELECT id FROM translation_keys WHERE key = 'signIn.telegramFirstTime'), 'ar', 'أول مرة؟ افتح بوت REDIX في تيليجرام، واضغط «ابدأ» ثم «شارك رقمي»، ثم ارجع واضغط «أرسل رمزًا آخر».'),
    ('7632e1d6-fc2d-4d5c-973f-30b00e91ec81', (SELECT id FROM translation_keys WHERE key = 'signIn.telegramFirstTime'), 'en', 'First time? Open REDIX''s bot in Telegram, tap Start, then Share my number, then come back and tap Send another code.'),
    ('1e949a86-5ef8-4220-9202-10da23ec88cb', (SELECT id FROM translation_keys WHERE key = 'signIn.openTelegram'), 'ar', 'افتح بوت REDIX'),
    ('08faab5b-f00b-443e-bc29-e9f8d612cf3a', (SELECT id FROM translation_keys WHERE key = 'signIn.openTelegram'), 'en', 'Open REDIX''s bot'),
    ('a1206100-7109-4237-b3e1-9d22bb3d134b', (SELECT id FROM translation_keys WHERE key = 'signIn.codeByWhatsApp'), 'ar', 'اضغط «افتح واتساب» ثم «إرسال»، وسيصلك الرمز في المحادثة. يعمل مرة واحدة خلال دقيقتين.'),
    ('b261df09-e4ef-426e-bd49-a0359db2501f', (SELECT id FROM translation_keys WHERE key = 'signIn.codeByWhatsApp'), 'en', 'Tap Open WhatsApp, then Send; the code comes back in the chat. It works once within 2 minutes.'),
    ('b3995731-a3ea-4c13-a7d5-c7daf893602c', (SELECT id FROM translation_keys WHERE key = 'signIn.openWhatsApp'), 'ar', 'افتح واتساب'),
    ('73fae94b-1552-4ee1-8fbd-f9d23893a132', (SELECT id FROM translation_keys WHERE key = 'signIn.openWhatsApp'), 'en', 'Open WhatsApp'),
    ('98e4ba7d-4293-45bc-85f2-966bbf94e559', (SELECT id FROM translation_keys WHERE key = 'signIn.whatsAppMessage'), 'ar', 'أريد رمز الدخول إلى REDIX'),
    ('00b14e5f-8729-4516-abc5-d97f82f7ec57', (SELECT id FROM translation_keys WHERE key = 'signIn.whatsAppMessage'), 'en', 'I want my REDIX sign-in code'),
    ('0e59cd08-7214-445c-af96-7086378c798f', (SELECT id FROM translation_keys WHERE key = 'signIn.orEmail'), 'ar', 'لم تصلك رسالة؟ سجّل الدخول ببريدك الإلكتروني.'),
    ('948e98e9-eb04-4748-b732-f53715cedbea', (SELECT id FROM translation_keys WHERE key = 'signIn.orEmail'), 'en', 'No message? Sign in with your email instead.'),
    ('cebc0fa3-aa37-4723-af3d-8e62b7bf3079', (SELECT id FROM translation_keys WHERE key = 'signIn.codeMessage'), 'ar', 'رمز الدخول إلى REDIX: {0}. يعمل مرة واحدة خلال دقيقتين. لا تشاركه مع أحد.'),
    ('834c230f-158e-4247-8cb3-1745c4943ee4', (SELECT id FROM translation_keys WHERE key = 'signIn.codeMessage'), 'en', 'Your REDIX sign-in code: {0}. It works once within 2 minutes. Do not share it.'),
    ('d4c856ec-5f25-49c4-94c2-770ca235c103', (SELECT id FROM translation_keys WHERE key = 'signIn.noAccountForNumber'), 'ar', 'لا يوجد حساب في REDIX بهذا الرقم.'),
    ('d042c3aa-81da-4b5e-9f1a-4da4e205d471', (SELECT id FROM translation_keys WHERE key = 'signIn.noAccountForNumber'), 'en', 'No REDIX account holds this number.'),
    ('c715e555-97ad-4a29-8765-3bd8df7e4ace', (SELECT id FROM translation_keys WHERE key = 'telegram.start'), 'ar', 'اضغط «شارك رقمي» ليصلك رمز الدخول إلى REDIX هنا.'),
    ('6f27424c-bcde-4020-ade8-425529b15162', (SELECT id FROM translation_keys WHERE key = 'telegram.start'), 'en', 'Tap Share my number to get your REDIX sign-in codes here.'),
    ('4d92f911-7802-415e-b0f7-9ee49db8f483', (SELECT id FROM translation_keys WHERE key = 'telegram.shareNumber'), 'ar', 'شارك رقمي'),
    ('3d06154a-93f6-43b8-ae17-8388767afaaa', (SELECT id FROM translation_keys WHERE key = 'telegram.shareNumber'), 'en', 'Share my number'),
    ('4a023408-867d-488f-96fa-62eab7fdb2cd', (SELECT id FROM translation_keys WHERE key = 'telegram.linked'), 'ar', 'تم. ارجع إلى REDIX واضغط «أرسل رمزًا آخر».'),
    ('dac2e10b-3e15-4405-892c-f0615f06c53c', (SELECT id FROM translation_keys WHERE key = 'telegram.linked'), 'en', 'Done. Go back to REDIX and tap Send another code.'),
    ('84e4f4a1-fe78-4032-bd72-22293e488056', (SELECT id FROM translation_keys WHERE key = 'telegram.shareYourOwn'), 'ar', 'شارك رقمك أنت، من زر «شارك رقمي».'),
    ('c9e966b0-b968-4167-b2b5-3336848bd057', (SELECT id FROM translation_keys WHERE key = 'telegram.shareYourOwn'), 'en', 'Share your own number, with the Share my number button.');

-- +goose Down
SELECT 1;
