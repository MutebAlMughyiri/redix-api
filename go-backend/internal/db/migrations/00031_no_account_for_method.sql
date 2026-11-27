-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- One check, one word (redix-api #107 D7, the owner, 27 Nov 2026): when a payment method pays from no account the person may use, the hint beside
-- the gray Send says the API's own word for it, accountNotOffered, so expenses.noAccountForMethod is said nowhere and goes.
DELETE FROM translations WHERE translation_key_id = (SELECT id FROM translation_keys WHERE key = 'expenses.noAccountForMethod');
DELETE FROM translation_keys WHERE key = 'expenses.noAccountForMethod';
