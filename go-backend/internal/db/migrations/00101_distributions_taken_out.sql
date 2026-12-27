-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A payout of «توزيعات الأرباح» is taken out of its account unless it came back, «مرتجع» ticked, where no «نوع الحركة» says which way it went
-- (the owner, 27 Dec 2026, findings row 677): every one kept before by the sign of its minus column alone turns, so a payout typed with neither
-- is taken out, as entries.Request.Counted keeps one now.
UPDATE entries SET amount = -amount
WHERE movement = 0 AND id IN (SELECT entry_tables.entry_id FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id
    JOIN items ON items.id = item_tables.item_id WHERE items.built_in = 2);

-- +goose Down
SELECT 1;
