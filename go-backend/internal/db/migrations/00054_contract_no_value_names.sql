-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A contract whose value is left empty has no value yet (redix-api #197), so its words are named for that, no longer for an open value
-- (redix-api #76 row 475, the owner, 7 Dec 2026); what they say does not change.
UPDATE translation_keys SET key = 'contracts.noValue' WHERE key = 'contracts.openValue';
UPDATE translation_keys SET key = 'contracts.filterNoValue' WHERE key = 'contracts.filterOpenValue';
UPDATE translation_keys SET key = 'contracts.valueNotSet' WHERE key = 'contracts.open';
UPDATE translation_keys SET key = 'reports.valueNotSet' WHERE key = 'reports.openValue';

-- +goose Down
SELECT 1;
