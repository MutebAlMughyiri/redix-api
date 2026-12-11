-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A mail cannot copy, so the mail's Copy code button and the page it opened are gone (the owner, 11 Dec 2026, redix-api #191): the code alone,
-- large and selectable. The page's two words go with it.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('copyCode.copy', 'copyCode.copied'));
DELETE FROM translation_keys WHERE key IN ('copyCode.copy', 'copyCode.copied');

-- +goose Down
SELECT 1;
