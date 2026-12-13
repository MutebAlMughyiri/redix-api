-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The bell's notifications by email (redix-api #124): on the person, the language they last signed in with, their emails' language (D6), and
-- whether a code or Google ever reached their address, 0 for every account until its next sign-in by email (R10, D11); a kind's email choice,
-- a row only where the person changed it from the kind's default, Kind.EmailsByDefault (D7); the welcome's kind; the notice's two templates at
-- the mail provider, rows the instance's own as the code mails' are (D4); and the words.
ALTER TABLE users ADD COLUMN language TEXT CHECK (language IN ('ar', 'en')) NOT NULL DEFAULT 'ar';
ALTER TABLE users ADD COLUMN email_is_proven INTEGER CHECK (email_is_proven IN (0, 1)) NOT NULL DEFAULT 0;

CREATE TABLE email_choices (
    user_id TEXT NOT NULL,
    kind INTEGER NOT NULL,
    by_email INTEGER CHECK (by_email IN (0, 1)) NOT NULL,
    PRIMARY KEY (user_id, kind),
    FOREIGN KEY (user_id) REFERENCES users (id) ON DELETE CASCADE,
    FOREIGN KEY (kind) REFERENCES lk_notification_kind (id)
) STRICT;

INSERT INTO lk_notification_kind (id, name) VALUES (12, 'AddedToProject');

INSERT INTO config_values (id, key, value) VALUES
    ('c450295f-1129-4752-ae8e-e35f7e786f8f', 'Email__Templates__Notice__ar', 'notice-ar'),
    ('c7679ef7-0c9e-413f-a362-d4559d39dee1', 'Email__Templates__Notice__en', 'notice-en');

INSERT INTO translation_keys (id, key, description) VALUES
    ('27675848-5658-4d45-8bef-cbd9884b88f1', 'notifications.addedToProject', ''),
    ('849cdef4-f71a-46f5-a3de-8cc969b9150a', 'emails.title', ''),
    ('ec6ded8e-cbf2-454f-b494-b8986f95f5a9', 'emails.explain', ''),
    ('16c404cf-1a3e-4f48-a874-f71aaea8a69b', 'emails.line', ''),
    ('fb0e9dce-199b-4c6c-896c-e52339465af8', 'emails.unknownKind', ''),
    ('cd849be1-297b-4e4a-adee-3f27706a749f', 'emails.notProven', ''),
    ('2c596ab5-091a-4c3b-961a-15d323ccddfb', 'emails.save', ''),
    ('2d87353c-dbf3-4a2e-91c6-63c34e568e6b', 'emails.loadFailed', ''),
    ('147f8c51-512c-4cdd-8f03-ba34197167f9', 'emails.noConnection', ''),
    ('93f8b0be-2c21-423f-ac90-c7b17660ace5', 'emails.refused', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('9d91bb94-7bfc-43a9-b925-95b60db05bd1', (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject'), 'ar', 'أُضفت إلى المشروع. ادخل إلى REDIX بهذا البريد.'),
    ('dceff9f2-29e8-41c6-8c9f-2510c05fac19', (SELECT id FROM translation_keys WHERE key = 'notifications.addedToProject'), 'en', 'You were added to the project. Sign in to REDIX with this email.'),
    ('f042de6a-4329-49a0-b280-39174b3478e5', (SELECT id FROM translation_keys WHERE key = 'emails.title'), 'ar', 'البريد الإلكتروني'),
    ('1995ca39-e476-4bc4-b4e3-124bc1377ef3', (SELECT id FROM translation_keys WHERE key = 'emails.title'), 'en', 'Email'),
    ('284fc0d4-3c16-40a5-9fe1-f0303a132cd9', (SELECT id FROM translation_keys WHERE key = 'emails.explain'), 'ar', 'اختر ما يصلك بالبريد مما يصلك في الإشعارات.'),
    ('4a867aac-b2a6-4b18-a26b-7bc091f2c0c1', (SELECT id FROM translation_keys WHERE key = 'emails.explain'), 'en', 'Choose which of your notifications also reach you by email.'),
    ('b388cb3b-67d7-4043-95d6-a190f21170be', (SELECT id FROM translation_keys WHERE key = 'emails.line'), 'ar', '{0} مفعّلة'),
    ('258849f1-0ed8-40f4-a6fa-4cd483bf7e27', (SELECT id FROM translation_keys WHERE key = 'emails.line'), 'en', '{0} on'),
    ('d7652b22-6645-449a-9cd1-5e331b659af9', (SELECT id FROM translation_keys WHERE key = 'emails.unknownKind'), 'ar', 'نوع الإشعار غير صحيح.'),
    ('7a7f81d1-65f3-49c7-9339-267a6a2a1110', (SELECT id FROM translation_keys WHERE key = 'emails.unknownKind'), 'en', 'That kind of notification does not exist.'),
    ('c5e91272-4969-4971-9614-7e41d3e4ef8b', (SELECT id FROM translation_keys WHERE key = 'emails.notProven'), 'ar', 'لن يصلك إلا الترحيب حتى تدخل مرة بهذا البريد أو تؤكده من «بريدي».'),
    ('03cda73c-bd6a-4241-9905-2e2a6a0b9b2d', (SELECT id FROM translation_keys WHERE key = 'emails.notProven'), 'en', 'Only the welcome reaches you until you sign in once with this email or confirm it in My email.'),
    ('4bb3a341-bd80-459a-a25f-269ef15430cd', (SELECT id FROM translation_keys WHERE key = 'emails.save'), 'ar', 'حفظ'),
    ('2cd4814b-a286-4aac-a9ba-7a8b0cbe02d6', (SELECT id FROM translation_keys WHERE key = 'emails.save'), 'en', 'Save'),
    ('036d46db-c316-420a-9e5e-d90623ae5108', (SELECT id FROM translation_keys WHERE key = 'emails.loadFailed'), 'ar', 'تعذّرت قراءة اختيارات البريد. تحقق من الشبكة وحاول مرة أخرى.'),
    ('d3cf2a65-7091-4f76-81a6-37fbd0789554', (SELECT id FROM translation_keys WHERE key = 'emails.loadFailed'), 'en', 'Could not read your email choices. Check the network and try again.'),
    ('6f3091ba-a455-4cf2-9f69-f056163891e3', (SELECT id FROM translation_keys WHERE key = 'emails.noConnection'), 'ar', 'لا يوجد اتصال بالخادم. حاول مرة أخرى.'),
    ('6d74972a-65e6-427e-a377-67905a3c3b77', (SELECT id FROM translation_keys WHERE key = 'emails.noConnection'), 'en', 'No connection to the server. Try again.'),
    ('023f7950-e365-44bf-9ee7-d70a941d50bd', (SELECT id FROM translation_keys WHERE key = 'emails.refused'), 'ar', 'رُفض هذا التغيير.'),
    ('44e52ab3-d3e9-4cee-910e-f700d973ff78', (SELECT id FROM translation_keys WHERE key = 'emails.refused'), 'en', 'This change was refused.');

-- +goose Down
SELECT 1;
