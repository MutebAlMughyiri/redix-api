-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The sign-in and My email say an email's own refusals in their own words, as every other refusal of theirs, the words Users already says
-- them in, so no screen picks a refusal's words from its code's first letters (findings row 701).
INSERT INTO translation_keys (id, key, description) VALUES
    ('0194f8b2-5d1e-7a20-9b43-6c7d8e9fa001', 'signIn.emailInvalid', ''),
    ('0194f8b2-5d1e-7a20-9b43-6c7d8e9fa002', 'signIn.emailTaken', '');
INSERT INTO translations (id, translation_key_id, language, value)
SELECT '0194f8b2-5d1e-7a20-9b44-6c7d8e9fa001', (SELECT id FROM translation_keys WHERE key = 'signIn.emailInvalid'), language, value
FROM translations WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.emailInvalid')
UNION ALL
SELECT '0194f8b2-5d1e-7a20-9b44-6c7d8e9fa002', (SELECT id FROM translation_keys WHERE key = 'signIn.emailInvalid'), language, value
FROM translations WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.emailInvalid')
UNION ALL
SELECT '0194f8b2-5d1e-7a20-9b44-6c7d8e9fa003', (SELECT id FROM translation_keys WHERE key = 'signIn.emailTaken'), language, value
FROM translations WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.emailTaken')
UNION ALL
SELECT '0194f8b2-5d1e-7a20-9b44-6c7d8e9fa004', (SELECT id FROM translation_keys WHERE key = 'signIn.emailTaken'), language, value
FROM translations WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'users.emailTaken');

-- +goose Down
SELECT 1;
