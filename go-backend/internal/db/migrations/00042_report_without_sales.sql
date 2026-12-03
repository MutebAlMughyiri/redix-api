-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- The periodic report no longer says the revenue and the surplus without sales (the owner, 3 Dec 2026), so their word goes.
DELETE FROM translations WHERE translation_key_id IN (SELECT id FROM translation_keys WHERE key = 'summary.surplusWithoutSales');
DELETE FROM translation_keys WHERE key = 'summary.surplusWithoutSales';

-- +goose Down
SELECT 1;
