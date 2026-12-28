-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The net cost stands once on the home, in «البيع والربح», named «التكلفة (المصروفات - الإيرادات)» (the owner, 28 Dec 2026, redix-api #229
-- G18), so the box of its own and its hint go; the periodic report's line, the home's (D5), takes the same name.
UPDATE translations SET value = 'التكلفة (المصروفات - الإيرادات)'
    WHERE language = 'ar' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'summary.netCost');
UPDATE translations SET value = 'Cost (expenses - revenue)'
    WHERE language = 'en' AND translation_key_id = (SELECT id FROM translation_keys WHERE key = 'summary.netCost');
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'summary.netCostHint');
DELETE FROM translation_keys WHERE key = 'summary.netCostHint';

-- +goose Down
SELECT 1;
