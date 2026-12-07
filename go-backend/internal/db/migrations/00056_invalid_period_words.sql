-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A VAT statement whose period ends before it starts is refused invalidPeriod, which had no words, so a client could show only the bare code
-- (redix-api #76 row 481).
INSERT INTO translation_keys (id, key, description) VALUES
    ('15e1cba7-5c37-4f61-89a2-c8706b418b05', 'reports.invalidPeriod', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('7435348e-0552-4bc8-a863-7e63c8153d36', '15e1cba7-5c37-4f61-89a2-c8706b418b05', 'ar', 'تنتهي الفترة قبل أن تبدأ.'),
    ('39c409e9-ba9d-4f20-97f0-8a185196a4ec', '15e1cba7-5c37-4f61-89a2-c8706b418b05', 'en', 'The period ends before it starts.');

-- +goose Down
SELECT 1;
