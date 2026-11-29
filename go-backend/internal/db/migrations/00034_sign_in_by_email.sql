-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A person signs in with their username or their email (redix-api #91 R1; the owner, 30 Nov 2026), so the sign-in field says both, in the
-- words Forgot password already uses (auth.loginOrEmail), and a refusal names the email too (#91 R5). The words change, not the keys, so the
-- app's builds already installed say it at once.
UPDATE translations SET value = 'اسم المستخدم أو البريد' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.username');
UPDATE translations SET value = 'Username or email' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.username');
UPDATE translations SET value = 'اسم المستخدم أو البريد أو كلمة المرور غير صحيح.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.invalidCredentials');
UPDATE translations SET value = 'The username, email or password is wrong.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'signIn.invalidCredentials');
