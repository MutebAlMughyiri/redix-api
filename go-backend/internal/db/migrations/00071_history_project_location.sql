-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A changed project location is a History line of its own kind, «موقع المشروع», since a map link reads as no text (findings row 523; the owner,
-- 12 Dec 2026, shipped with app build 61).
INSERT INTO translation_keys (id, key, description) VALUES
    ('32bb5935-a286-4448-9085-6d97257d26be', 'history.thing.projectLocation', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('2cdf98fd-4a0b-4bf6-a6e7-6c099ab80a6d', (SELECT id FROM translation_keys WHERE key = 'history.thing.projectLocation'), 'ar', 'موقع المشروع'),
    ('3f961b9f-cc52-4f07-9437-8d98b52b1add', (SELECT id FROM translation_keys WHERE key = 'history.thing.projectLocation'), 'en', 'project location');

-- +goose Down
SELECT 1;
