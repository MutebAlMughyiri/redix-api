-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A supplier has no usual item any more: nothing used it, since Add entry asks the table first and the supplier inside it (findings row 446,
-- the owner, 5 Dec 2026). Its History lines stay, saying the supplier changed.
DROP TABLE supplier_default_items;
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key IN ('suppliers.defaultItem', 'suppliers.noDefaultItem', 'suppliers.unknownItem'));
DELETE FROM translation_keys WHERE key IN ('suppliers.defaultItem', 'suppliers.noDefaultItem', 'suppliers.unknownItem');

-- +goose Down
SELECT 1;
