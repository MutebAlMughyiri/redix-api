-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A column's choice is written in the history as a column choice, no longer under the retired lists' «خيار القائمة», which stays for their old
-- lines (redix-api #76 row 465).
INSERT INTO translation_keys (id, key, description) VALUES
    ('89a7aa9c-1b00-4244-ba8b-e442ab2f755f', 'history.thing.columnChoice', '');
INSERT INTO translations (id, translation_key_id, language, value) VALUES
    ('61b98798-ba33-4eb3-8bff-111b1b37ddb4', '89a7aa9c-1b00-4244-ba8b-e442ab2f755f', 'ar', 'خيار العمود'),
    ('c059fcda-7ef9-4303-9b12-1bfee446759d', '89a7aa9c-1b00-4244-ba8b-e442ab2f755f', 'en', 'column choice');

-- +goose Down
SELECT 1;
