-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A code may be typed for 2 minutes, no longer 15 (the owner, 11 Dec 2026): the words that say how long it lasts say 2 minutes, and the code's
-- screen counts them down, in the app and the web, then says the code has expired.
UPDATE translations SET value = replace(replace(value, '15 دقيقة', 'دقيقتين'), '15 minutes', '2 minutes')
    WHERE translation_key_id IN (SELECT id FROM translation_keys
        WHERE key IN ('signIn.codeSent', 'signIn.codeSentForMobile', 'email.signInBody', 'email.confirmBody'));

INSERT INTO translation_keys (id, key, description) VALUES
    ('408a329c-c7c9-43aa-9c00-fe4736e62edd', 'signIn.codeExpiresIn', ''),
    ('672f106d-c501-4935-95eb-2abd11c8180f', 'signIn.codeExpired', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('d937fb43-bba6-4c20-83c5-c22760c448ac', (SELECT id FROM translation_keys WHERE key = 'signIn.codeExpiresIn'), 'ar', 'تنتهي صلاحية الرمز بعد {0}'),
    ('8101fcfd-4912-42c6-a8b1-343079057f58', (SELECT id FROM translation_keys WHERE key = 'signIn.codeExpiresIn'), 'en', 'The code expires in {0}'),
    ('f7f5c372-0e2a-4271-a9e7-dfcc2195cb05', (SELECT id FROM translation_keys WHERE key = 'signIn.codeExpired'), 'ar', 'انتهت صلاحية الرمز. أرسل رمزًا آخر.'),
    ('35488ba8-0edb-4b5d-9a62-b89dc97751af', (SELECT id FROM translation_keys WHERE key = 'signIn.codeExpired'), 'en', 'The code has expired. Send another code.');

-- +goose Down
SELECT 1;
