-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A transfer is dated within the project's period and never in the future, as an entry is (BR-12): the app checked it alone, so a call that
-- skipped the app stored any date (redix-api #107 R3). The word its refusal says.
INSERT INTO translation_keys (id, key, description) VALUES
    ('0e378f2f-dc73-48a9-bd4b-7def46a112d9', 'transfers.invalidDate', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('a369ffe1-2adb-4c8c-ba96-45b8a34cd579', (SELECT id FROM translation_keys WHERE key = 'transfers.invalidDate'), 'ar', 'يجب أن يقع التاريخ ضمن فترة المشروع وألا يكون في المستقبل.'),
    ('7c73a2f1-9b4a-425b-a932-a9bd742dd8ec', (SELECT id FROM translation_keys WHERE key = 'transfers.invalidDate'), 'en', 'The date must fall within the project''s period and not in the future.');
