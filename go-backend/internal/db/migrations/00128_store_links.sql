-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The update screen opens REDIX's page in the store the phone came from, the links the web's sign-in names (the owner, 1 Jan 2027, redix-app
-- #139): each store's link is public, so GET /config answers it, and the one update link the screen opened before goes into each store's link
-- still empty, then goes, one shape only.
INSERT INTO config_values (id, key, value, is_public) VALUES
    ('e6a41e6b-e26a-44ca-85eb-5a5a3e2bc0d3', 'Stores__AppStore', '', 1),
    ('ff3292ca-1dee-487e-930e-bab20a09ec3c', 'Stores__GooglePlay', '', 1),
    ('29c011a5-4169-4a41-b66c-62bc5ac300c7', 'Stores__AppGallery', '', 1)
ON CONFLICT (key) DO UPDATE SET is_public = 1;
UPDATE config_values SET value = COALESCE((SELECT value FROM config_values WHERE key = 'appUpdateLink'), '')
WHERE key IN ('Stores__AppStore', 'Stores__GooglePlay', 'Stores__AppGallery') AND value = '';
DELETE FROM config_values WHERE key = 'appUpdateLink';

-- appMinimumBuild rises only once every store's link is set, so Update is never gray and the word saying why goes.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'update.noLink');
DELETE FROM translation_keys WHERE key = 'update.noLink';

-- +goose Down
SELECT 1;
