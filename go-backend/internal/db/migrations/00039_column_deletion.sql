-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A column is deleted now, never hidden (redix-api #111 Q3, Q4): its values go from the entries of its item. The columns hidden until now are
-- old data the new rules do not match, so they go the same way, with their values, and the hidden mark with them (the owner, 2 Dec 2026, D7).
-- History's earlier lines keep every value as it was typed, so this migration, no one's action, adds none.
UPDATE entries SET column_values = (
    SELECT json_group_object(kept.key, kept.value) FROM json_each(entries.column_values) AS kept
    WHERE kept.key NOT IN (SELECT item_columns.key FROM item_columns WHERE item_columns.is_hidden = 1 AND item_columns.item_id IN (
        SELECT expense_details.item_id FROM expense_details WHERE expense_details.entry_id = entries.id
        UNION SELECT contracts.item_id FROM contractor_payment_details JOIN contracts ON contracts.id = contractor_payment_details.contract_id
        WHERE contractor_payment_details.entry_id = entries.id)))
WHERE EXISTS (
    SELECT 1 FROM json_each(entries.column_values) AS held
    WHERE held.key IN (SELECT item_columns.key FROM item_columns WHERE item_columns.is_hidden = 1 AND item_columns.item_id IN (
        SELECT expense_details.item_id FROM expense_details WHERE expense_details.entry_id = entries.id
        UNION SELECT contracts.item_id FROM contractor_payment_details JOIN contracts ON contracts.id = contractor_payment_details.contract_id
        WHERE contractor_payment_details.entry_id = entries.id)));
DELETE FROM item_columns WHERE is_hidden = 1;
ALTER TABLE item_columns DROP COLUMN is_hidden;

-- +goose Down
SELECT 1;
