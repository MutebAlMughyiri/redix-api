-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A word nothing says (findings, 28 Nov 2026): an entry's gray Edit says the API's own reason since redix-app 090d049, an approved entry's
-- expenses.entryApproved, so entries.approvedCannotChange goes, as the hint's own word did in 00031.
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'entries.approvedCannotChange');
DELETE FROM translation_keys WHERE key = 'entries.approvedCannotChange';
