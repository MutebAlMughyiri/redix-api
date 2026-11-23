-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The words of the owner's web enhancements of 24 Nov 2026: My account on the status bar, an entry's time, the lists' column chooser and the
-- details panel's actions menu.
INSERT INTO translation_keys (id, key, description) VALUES
    ('a330b0cd-ba69-4785-ac83-cd911ee6e811', 'web.myAccount', ''),
    ('54272723-daf8-4bdb-96c7-73e77b8cb2fd', 'entries.time', ''),
    ('820e3c3a-020f-4765-b675-e4676a5d9f87', 'web.columns', ''),
    ('8562dcbe-d3ea-4838-923d-917621fa8ed6', 'web.actions', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('ab175865-ddb9-4c4e-a2b7-fa82472c963f', (SELECT id FROM translation_keys WHERE key = 'web.myAccount'), 'ar', 'حسابي'),
    ('4aa74862-3985-44a5-a01c-8e6fa90b1911', (SELECT id FROM translation_keys WHERE key = 'web.myAccount'), 'en', 'My account'),
    ('ec119ba4-17e2-4248-b4e4-0d2ac258e153', (SELECT id FROM translation_keys WHERE key = 'entries.time'), 'ar', 'الوقت'),
    ('f213a107-8177-4a0a-9e27-f1b3d03bf78c', (SELECT id FROM translation_keys WHERE key = 'entries.time'), 'en', 'Time'),
    ('61fd2fa5-5615-419c-ac5f-0a5dba1af200', (SELECT id FROM translation_keys WHERE key = 'web.columns'), 'ar', 'الأعمدة'),
    ('41556aff-28b2-46df-b551-d7675c2fa9ab', (SELECT id FROM translation_keys WHERE key = 'web.columns'), 'en', 'Columns'),
    ('e7cb6b3b-901f-4be7-a390-c45e45e407fe', (SELECT id FROM translation_keys WHERE key = 'web.actions'), 'ar', 'الإجراءات'),
    ('e88fac61-b404-4372-818a-e67f55f6dcfd', (SELECT id FROM translation_keys WHERE key = 'web.actions'), 'en', 'Actions');
