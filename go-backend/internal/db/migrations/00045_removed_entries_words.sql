-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A table or an item kept by entries nobody sees any more says so (findings row 453).
UPDATE translations SET value = 'في هذا الجدول قيود، أو قيود حُذفت بعد اعتمادها، فلا يُحذف ولا يتحوّل إلى عقد أو العكس.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.tableHasEntries');
UPDATE translations SET value = 'This table has entries, or entries removed after their approval, so it is not removed, does not become a contract and does not stop being one.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.tableHasEntries');
UPDATE translations SET value = 'هذا البند عليه قيود، أو قيود حُذفت بعد اعتمادها، فلا يتغيّر جانبه.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasEntries');
UPDATE translations SET value = 'This item has entries, or entries removed after their approval, so its side cannot change.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.itemHasEntries');

-- +goose Down
SELECT 1;
