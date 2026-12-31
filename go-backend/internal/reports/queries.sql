-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: WaitingByKind :many
-- What waits for approval in the project, by kind: how many and how much; the entries of the tables in unseen, a JSON list, are left out (#106).
SELECT kind, count(*) AS entries, CAST(SUM(amount) AS INTEGER) AS total FROM entries
WHERE project_id = sqlc.arg(project_id) AND status = sqlc.arg(pending_approval)
    AND id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
GROUP BY kind;

-- name: ItemTotalsOf :many
-- What each item of the project came to (ItemTotals, BR-02, BR-05): an expense item's approved expenses, a revenue item's approved revenue.
-- The entries of the tables in unseen, a JSON list, are left out (#106). With how many approved entries each holds, and how many of its tables
-- hold one, as its own report counts them (findings row 328).
SELECT item_tables.item_id, CAST(SUM(entries.amount) AS INTEGER) AS total,
    COUNT(*) AS entries, COUNT(DISTINCT item_tables.id) AS tables
FROM entries JOIN entry_tables ON entry_tables.entry_id = entries.id JOIN item_tables ON item_tables.id = entry_tables.table_id
WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = sqlc.arg(approved)
    AND entry_tables.table_id NOT IN (SELECT hidden.value FROM json_each(sqlc.arg(unseen)) AS hidden)
GROUP BY item_tables.item_id;

-- name: LatestPeriodicReport :many
-- The project's latest periodic report, the one owner of what follows it: the next takes its number plus one
-- (AC-29.3), starts its expenses' difference from its expenses (BR-09), and marks new what was approved after it (BR-26).
SELECT number, issued_at, expenses_total FROM periodic_reports WHERE project_id = ? ORDER BY number DESC LIMIT 1;

-- name: PeriodicReportsOf :many
SELECT number, issued_at, expenses_total FROM periodic_reports WHERE project_id = ? ORDER BY number DESC;

-- name: PeriodicReportSnapshot :many
SELECT snapshot FROM periodic_reports WHERE project_id = ? AND number = ?;

-- name: AddPeriodicReport :exec
INSERT INTO periodic_reports (id, project_id, number, issued_at, issued_by_user_id, expenses_total, snapshot) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: ApprovedTotalsOfTables :many
-- What is approved in each of the tables named, a JSON list of ids: the capital each table of the capital item holds, summed in the database
-- rather than from every entry of the project (redix-api #240 S2).
SELECT entry_tables.table_id, CAST(SUM(entries.amount) AS INTEGER) AS total
FROM json_each(sqlc.arg(tables)) AS named JOIN entry_tables ON entry_tables.table_id = named.value JOIN entries ON entries.id = entry_tables.entry_id
WHERE entries.status = sqlc.arg(approved)
GROUP BY entry_tables.table_id;
