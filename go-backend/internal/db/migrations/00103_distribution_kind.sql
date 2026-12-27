-- +goose Up
-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- A payout of «توزيعات الأرباح» is kept as typed, below zero only when it came back, «مرتجع», and its own kind takes it out of its account, as an
-- expense's does (the owner, 27 Dec 2026: "dont make the default entry as negative. negative only if returned. change the formulas"). Every entry
-- of a distribution table turns to that kind, and its amount the other way, so each moves its account and the partners' equity as before.
INSERT INTO lk_entry_kind (id, name) VALUES (4, 'Distribution');

UPDATE entries SET kind = 4, amount = -amount
WHERE id IN (SELECT entry_tables.entry_id FROM entry_tables JOIN item_tables ON item_tables.id = entry_tables.table_id
    JOIN items ON items.id = item_tables.item_id WHERE items.built_in = 2);

-- A periodic report that holds a payout keeps its tables as they were when issued: below zero, or added to its account before findings row 677,
-- so its surplus and what remains would not match the formulas that now take a payout off. It goes, as data the change leaves unmatched does.
DELETE FROM periodic_reports WHERE json_extract(snapshot, '$.distributions') <> 0;

-- +goose Down
SELECT 1;
