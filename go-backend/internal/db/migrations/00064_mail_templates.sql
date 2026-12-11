-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A code's mail is one of Resend's templates, which holds its subject and words (redix-api #191, approved 11 Dec 2026): the mails' four words go,
-- and the two the mail's Copy code page says arrive.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys
    WHERE key IN ('email.signInSubject', 'email.signInBody', 'email.confirmSubject', 'email.confirmBody'));
DELETE FROM translation_keys WHERE key IN ('email.signInSubject', 'email.signInBody', 'email.confirmSubject', 'email.confirmBody');

INSERT INTO translation_keys (id, key, description) VALUES
    ('4bc1c4ef-2fd9-464c-934c-92d7e9867308', 'copyCode.copy', ''),
    ('661d55ee-382e-4696-b2c2-53282d3eef76', 'copyCode.copied', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('ebdcab0e-0f12-4d08-a4ec-cd22bb22d61d', (SELECT id FROM translation_keys WHERE key = 'copyCode.copy'), 'ar', 'نسخ الرمز'),
    ('184ae492-ac0c-47d0-9336-ae58369b18f1', (SELECT id FROM translation_keys WHERE key = 'copyCode.copy'), 'en', 'Copy code'),
    ('66132ed6-640b-4d22-92a9-37c6873f8fe1', (SELECT id FROM translation_keys WHERE key = 'copyCode.copied'), 'ar', 'نُسخ الرمز. ارجع إلى REDIX والصقه.'),
    ('1a314abd-726b-4687-8163-27e8a3ba2148', (SELECT id FROM translation_keys WHERE key = 'copyCode.copied'), 'en', 'Copied. Go back to REDIX and paste it.');

-- The templates each mail goes out as, rows the instance's own, so a move to another mail provider changes only these (the owner, 11 Dec 2026);
-- and the settings of the Postfix relay the mail no longer passes through, with nothing left to read them (removed means no shim).
INSERT INTO config_values (id, key, value) VALUES
    ('f5a162e5-c590-4d97-8228-c7889cb770ae', 'Email__Templates__SignIn__ar', 'sign-in-ar'),
    ('3806ebef-6dd6-4ef3-af9a-d63c8870c00b', 'Email__Templates__SignIn__en', 'sign-in-en'),
    ('9a9447bf-83d4-493e-897e-363a7a7bba25', 'Email__Templates__Confirm__ar', 'confirm-ar'),
    ('85c1b398-3941-4f92-a0b7-ca8142454038', 'Email__Templates__Confirm__en', 'confirm-en');
DELETE FROM config_values WHERE key IN ('Email__Smtp', 'Email__RelayLogin', 'Email__RelayKey');

-- +goose Down
SELECT 1;
