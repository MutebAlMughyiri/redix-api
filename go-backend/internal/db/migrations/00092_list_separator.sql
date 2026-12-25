-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The separator a list of names is joined by, «، » in Arabic and ", " in English, so no screen types the Arabic comma into an English line
-- (findings row 639).
INSERT INTO translation_keys (id, key, description) VALUES
    ('3567b3e1-adb2-46ee-a4cb-d180306d29e8', 'common.listSeparator', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('d30188dc-60d5-4078-9784-fbc1ea8432f7', (SELECT id FROM translation_keys WHERE key = 'common.listSeparator'), 'ar', '، '),
    ('61e04c1a-017c-4e65-a9c0-fcc9e41c9473', (SELECT id FROM translation_keys WHERE key = 'common.listSeparator'), 'en', ', ');

-- +goose Down
SELECT 1;
