-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A table with entries is turned into a contract and back, its entries becoming its payments or purchases again (the owner, 7 Dec 2026); only its
-- removal is refused while an entry is in it, so the refusal says that alone.
UPDATE translations SET value = 'في هذا الجدول قيود، أو قيود حُذفت بعد اعتمادها، فلا يُحذف.' WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.tableHasEntries');
UPDATE translations SET value = 'This table has entries, or entries removed after their approval, so it is not removed.' WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'categories.tableHasEntries');

-- +goose Down
SELECT 1;
