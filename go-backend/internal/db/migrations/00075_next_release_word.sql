-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The reason a control parked for its release gives (redix-api #208: every control is drawn, gray with its reason): VAT refund, gray until the
-- next release (redix-app #113), said nothing to whoever holds See VAT, in the app and on the web (findings row 536).
INSERT INTO translation_keys (id, key, description) VALUES
    ('b2768a47-6382-458c-b2d2-412a506c5e15', 'common.nextRelease', '');

INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('08c6c657-c6b8-4be9-94c2-a3d034576483', (SELECT id FROM translation_keys WHERE key = 'common.nextRelease'), 'ar', 'يأتي في الإصدار القادم'),
    ('036e3b4a-bf2e-4084-a622-009c860b2321', (SELECT id FROM translation_keys WHERE key = 'common.nextRelease'), 'en', 'Comes in the next release');

-- +goose Down
SELECT 1;
