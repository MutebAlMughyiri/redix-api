-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: AccountsOf :many
-- A project's accounts, banks first, then in the order they were added (AC-22.1), each with who holds it.
SELECT accounts.*, COALESCE(account_custodians.user_id, '') AS custodian_id, COALESCE(users.display_name, '') AS custodian_name
FROM accounts LEFT JOIN account_custodians ON account_custodians.account_id = accounts.id LEFT JOIN users ON users.id = account_custodians.user_id
WHERE accounts.project_id = ? ORDER BY accounts.type, accounts.id;

-- name: AccountOf :one
SELECT * FROM accounts WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: CustodianOf :many
SELECT * FROM account_custodians WHERE account_id = ?;

-- name: SaveAccount :exec
INSERT INTO accounts (id, project_id, type, name, is_active) VALUES (?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET name = excluded.name, is_active = excluded.is_active;

-- name: RemoveAccount :exec
DELETE FROM accounts WHERE id = ?;

-- name: SaveCustodian :exec
INSERT INTO account_custodians (account_id, user_id) VALUES (?, ?) ON CONFLICT (account_id) DO UPDATE SET user_id = excluded.user_id;

-- name: RemoveCustodian :exec
DELETE FROM account_custodians WHERE account_id = ?;

-- name: IsMember :one
-- Whether the user holds anything in the project.
SELECT EXISTS (SELECT 1 FROM project_permissions WHERE project_id = sqlc.arg(project_id) AND user_id = sqlc.arg(user_id));

-- name: AccountEntryTotals :many
-- What the entries of status of each account of the project came to, by kind, which ledger.Kind.Signed moves in or out (BR-10), and by whether
-- each amount is above nothing, so every entry of a total moves its account the same way: the balances add them all, and what waits to leave
-- adds those taking money out (accounts.WaitingOut, redix-api #232). The entries of the tables in unseen, a JSON list, are left out, for someone
-- who does not see them (#106 D6). An entry with no account moves none (redix-api #193 R8). A hidden table's entries are looked up from the
-- tables hidden, so none is looked up when none is (#87).
SELECT entry_accounts.account_id, entries.kind, CAST(SUM(entries.amount) AS INTEGER) AS total
FROM entries JOIN entry_accounts ON entry_accounts.entry_id = entries.id WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = sqlc.arg(status)
    AND entries.id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value)
GROUP BY entry_accounts.account_id, entries.kind, entries.amount > 0;

-- name: TransferTotals :many
-- What the project's transfers moved for each account (FR-23): what it received less what it sent.
SELECT moved.account_id, CAST(SUM(moved.amount) AS INTEGER) AS total FROM (
    SELECT transfers.to_account_id AS account_id, transfers.amount FROM transfers WHERE transfers.project_id = sqlc.arg(project_id)
    UNION ALL SELECT transfers.from_account_id, -transfers.amount FROM transfers WHERE transfers.project_id = sqlc.arg(project_id)
) AS moved GROUP BY moved.account_id;

-- name: AccountsUsed :many
-- The project's accounts that something names, which then stay: an entry in any status, an actual-balances check, or a transfer either way (R15).
-- Each account is asked of the indexes on its id, so the reading does not grow with the project's entries (findings row 671).
SELECT accounts.id FROM accounts WHERE accounts.project_id = sqlc.arg(project_id) AND (
    EXISTS (SELECT 1 FROM entry_accounts WHERE entry_accounts.account_id = accounts.id)
    OR EXISTS (SELECT 1 FROM reconciliation_balances WHERE reconciliation_balances.account_id = accounts.id)
    OR EXISTS (SELECT 1 FROM transfers WHERE transfers.from_account_id = accounts.id)
    OR EXISTS (SELECT 1 FROM transfers WHERE transfers.to_account_id = accounts.id));

-- name: ApprovedTotalsByKind :many
-- What the approved entries came to by kind, but those of the tables in unseen (#106).
SELECT entries.kind, CAST(SUM(entries.amount) AS INTEGER) AS total FROM entries
WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = sqlc.arg(approved) AND entries.id NOT IN (SELECT entry_tables.entry_id FROM json_each(sqlc.arg(unseen)) AS hidden CROSS JOIN entry_tables ON entry_tables.table_id = hidden.value) GROUP BY entries.kind;

-- name: TransferLanded :one
-- Whether the transfer the id names, once kept, was the same person's in the project: a repeat whose first answer was lost; no row for an id not
-- kept yet (findings row 685).
SELECT CAST(project_id = ? AND created_by_user_id = ? AS BOOLEAN) AS repeated FROM transfers WHERE id = ?;

-- name: AddTransfer :exec
INSERT INTO transfers (id, project_id, from_account_id, to_account_id, amount, date, notes, created_by_user_id, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: LatestReconciliation :many
SELECT * FROM reconciliations WHERE project_id = ? ORDER BY at DESC, id DESC LIMIT 1;

-- name: BalancesOf :many
SELECT * FROM reconciliation_balances WHERE reconciliation_id = ?;

-- name: AddReconciliation :exec
INSERT INTO reconciliations (id, project_id, at, user_id, actual_total, difference) VALUES (?, ?, ?, ?, ?, ?);

-- name: AddReconciliationBalance :exec
INSERT INTO reconciliation_balances (reconciliation_id, account_id, actual_balance) VALUES (?, ?, ?);
