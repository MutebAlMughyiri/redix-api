-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: WaitingByKind :many
-- What waits for approval in the project, by kind: how many and how much; the entries of the tables in unseen, a JSON list, are left out (#106).
SELECT kind, count(*) AS entries, CAST(SUM(amount) AS INTEGER) AS total FROM entries
WHERE project_id = sqlc.arg(project_id) AND status = 1
    AND id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
GROUP BY kind;

-- name: ItemTotalsOf :many
-- What each item of the project came to (ItemTotals, BR-02, BR-05): an expense item's approved expenses, a revenue item's approved revenue, the
-- capital item what the partners put in less what they took out. The entries of the tables in unseen, a JSON list, are left out (#106), an
-- unseen partner's movements too (#184 D5). With
-- how many approved entries each holds, and how many of its tables hold one - a purchase's or a revenue's subgroup, a partner's -, as its own
-- report counts them (findings row 328).
SELECT moved.item_id, CAST(SUM(moved.amount) AS INTEGER) AS total, COUNT(*) AS entries, COUNT(DISTINCT moved.table_id) AS tables FROM (
    SELECT expense_details.item_id, entries.amount, CASE WHEN entries.kind = 0 THEN expense_details.subgroup_id END AS table_id
    FROM expense_details JOIN entries ON entries.id = expense_details.entry_id
    WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = 2 AND entries.id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
    UNION ALL SELECT revenue_details.item_id, entries.amount, revenue_details.subgroup_id FROM revenue_details JOIN entries ON entries.id = revenue_details.entry_id
    WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = 2 AND entries.id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
    UNION ALL SELECT items.id, CASE WHEN entries.kind = 3 THEN -entries.amount ELSE entries.amount END, capital_movement_details.partner_id
    FROM capital_movement_details JOIN entries ON entries.id = capital_movement_details.entry_id
        JOIN categories ON categories.project_id = entries.project_id JOIN items ON items.category_id = categories.id AND items.type = 6
    WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = 2 AND entries.id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
) AS moved GROUP BY moved.item_id;

-- name: LatestPeriodicReport :many
-- The project's latest periodic report, the one owner of what follows it (PeriodicReport.LatestOfAsync): the next takes its number plus one
-- (AC-29.3), starts its expenses' difference from its expenses (BR-09), and marks new what was approved after it (BR-26).
SELECT number, issued_at, expenses_total FROM periodic_reports WHERE project_id = ? ORDER BY number DESC LIMIT 1;

-- name: PeriodicReportsOf :many
SELECT number, issued_at, expenses_total FROM periodic_reports WHERE project_id = ? ORDER BY number DESC;

-- name: PeriodicReportSnapshot :many
SELECT snapshot FROM periodic_reports WHERE project_id = ? AND number = ?;

-- name: AddPeriodicReport :exec
INSERT INTO periodic_reports (id, project_id, number, issued_at, issued_by_user_id, expenses_total, snapshot) VALUES (?, ?, ?, ?, ?, ?, ?);
