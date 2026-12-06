-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A contract is a table that ticks its columns like any other (redix-api #196), so no refusal says a contract needs a column set first.
DELETE FROM translation_keys WHERE key = 'contracts.setNeeded';

-- +goose Down
SELECT 1;
