-- Copyright 2026 Tech Details. All rights reserved.
-- Use of this file is governed by the LICENSE file at the root of this repository.

-- name: EntryOf :one
SELECT * FROM entries WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: EntryExists :one
SELECT EXISTS (SELECT 1 FROM entries WHERE id = ?);

-- name: EntriesBefore :many
-- The newest take of a project's entries but those removed, listed after the entry at (created_at, number), newest first: the entries list
-- reads a batch at a time through the index on their order (#87).
SELECT * FROM entries WHERE project_id = sqlc.arg(project_id) AND status <> sqlc.arg(removed) AND (created_at, number) < (sqlc.arg(created_at), CAST(sqlc.arg(number) AS INTEGER))
ORDER BY created_at DESC, number DESC LIMIT sqlc.arg(take);

-- name: EntriesToCount :many
-- What decides who sees each of a project's entries but those removed, and whether a search keeps it: what the count under the filters reads,
-- in one statement and nothing more of each (findings row 337).
SELECT entries.number, entries.kind, entries.status, entries.entry_date, entries.amount, entries.created_by_user_id, entry_tables.table_id,
    COALESCE(entry_suppliers.supplier_id, '') AS supplier_id
FROM entries JOIN entry_tables ON entry_tables.entry_id = entries.id LEFT JOIN entry_suppliers ON entry_suppliers.entry_id = entries.id
WHERE entries.project_id = sqlc.arg(project_id) AND entries.status <> sqlc.arg(removed);

-- name: ApprovedEntriesByTable :many
-- How many approved entries each of the tables named, a JSON list of ids, holds (#184), counted in the database rather than by reading every
-- entry (findings row 350), from each table's own entries rather than every entry of the project (redix-api #232).
SELECT entry_tables.table_id AS table_id, COUNT(*) AS entries
FROM json_each(sqlc.arg(tables)) AS named JOIN entry_tables ON entry_tables.table_id = named.value JOIN entries ON entries.id = entry_tables.entry_id
WHERE entries.status = sqlc.arg(approved)
GROUP BY entry_tables.table_id;

-- name: ApprovedEntriesOf :many
-- A project's approved entries, oldest first by their date then their number: what the item reports count (#106), read in the database rather
-- than by reading every entry (findings row 547).
SELECT * FROM entries WHERE project_id = sqlc.arg(project_id) AND status = sqlc.arg(approved) ORDER BY entry_date, number;

-- name: ApprovedEntriesInTables :many
-- A project's approved entries in the tables named, a JSON list of ids, oldest first by their date then their number: what one item's report
-- or one contract's shows, read through each table's own entries rather than every entry of the project (redix-api #240 S1, S2); CROSS JOIN
-- keeps that order, since joined plainly SQLite walked every approved entry of the project first (redix-api #240 Q2).
SELECT entries.* FROM json_each(sqlc.arg(tables)) AS named CROSS JOIN entry_tables ON entry_tables.table_id = named.value
    CROSS JOIN entries ON entries.id = entry_tables.entry_id
WHERE entries.project_id = sqlc.arg(project_id) AND entries.status = sqlc.arg(approved)
ORDER BY entries.entry_date, entries.number;

-- name: ApprovedExpensesBetween :many
-- A project's approved expenses, purchases and contractor payments, dated from first to last, both days included, oldest first by their date
-- then their number: what the VAT statement lists (UC-056, redix-app #113), read in the database rather than by reading every entry (findings
-- row 547).
SELECT * FROM entries
WHERE project_id = sqlc.arg(project_id) AND status = sqlc.arg(approved) AND kind IN (sqlc.arg(purchase), sqlc.arg(contractor_payment))
    AND entry_date >= sqlc.arg(first) AND entry_date <= sqlc.arg(last)
ORDER BY entry_date, number;

-- name: PendingEntriesOf :many
SELECT * FROM entries WHERE project_id = sqlc.arg(project_id) AND status = sqlc.arg(pending_approval) ORDER BY created_at, number;

-- name: NextEntryNumber :one
-- The project's next entry number (FR-54, D3): its counter moves and answers in one statement, so two entries never share a number and a number
-- taken is never given again.
UPDATE projects SET last_entry_number = last_entry_number + 1 WHERE id = ? RETURNING last_entry_number;

-- name: SaveEntry :exec
INSERT INTO entries (id, project_id, kind, status, entry_date, amount, description, created_by_user_id, created_at, approved_at, column_values, number,
    movement)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET kind = excluded.kind, status = excluded.status, entry_date = excluded.entry_date, amount = excluded.amount,
    description = excluded.description, approved_at = excluded.approved_at, column_values = excluded.column_values, movement = excluded.movement;

-- name: RemoveEntry :exec
DELETE FROM entries WHERE id = ?;

-- name: EntryAccountsOf :many
-- The accounts of the entries named, a JSON list of the project's own ids; an entry with none has no row (redix-api #193 R8).
SELECT entry_accounts.* FROM json_each(sqlc.arg(entries)) AS named CROSS JOIN entry_accounts ON entry_accounts.entry_id = named.value;

-- name: EntryPaymentMethodsOf :many
-- The payment methods of the entries named, a JSON list of the project's own ids; an entry with none has no row (redix-api #193 R8).
SELECT entry_payment_methods.* FROM json_each(sqlc.arg(entries)) AS named
CROSS JOIN entry_payment_methods ON entry_payment_methods.entry_id = named.value;

-- name: EntrySuppliersOf :many
-- The suppliers of the entries named, a JSON list of the project's own ids; an entry with none has no row (redix-api #193 R8).
SELECT entry_suppliers.* FROM json_each(sqlc.arg(entries)) AS named CROSS JOIN entry_suppliers ON entry_suppliers.entry_id = named.value;

-- name: EntryFilesOf :many
-- The files of the entries named, a JSON list of the project's own ids, the oldest first, each with its name and type (#87) and where it is kept,
-- which the VAT statement's files read (redix-app #113).
SELECT entry_attachments.entry_id, entry_attachments.attachment_id, entry_attachments.role, attachments.file_name, attachments.content_type,
    attachments.uploaded_at, attachments.sha256, attachments.storage_path
FROM json_each(sqlc.arg(entries)) AS named CROSS JOIN entry_attachments ON entry_attachments.entry_id = named.value
JOIN attachments ON attachments.id = entry_attachments.attachment_id ORDER BY attachments.uploaded_at, attachments.id;

-- name: FileOnAnotherEntry :one
-- Whether bytes of this sha256 are on an entry of the project other than editing (BR-22, #87).
SELECT EXISTS (SELECT 1 FROM entry_attachments JOIN attachments ON attachments.id = entry_attachments.attachment_id
    WHERE attachments.project_id = sqlc.arg(project_id) AND attachments.sha256 = sqlc.arg(sha256) AND entry_attachments.entry_id <> sqlc.arg(editing));

-- name: AttachmentOf :one
SELECT * FROM attachments WHERE id = sqlc.arg(id) AND project_id = sqlc.arg(project_id);

-- name: AddEntryTable :exec
INSERT INTO entry_tables (entry_id, table_id, is_outside_contract) VALUES (?, ?, ?);

-- name: AddEntryAccount :exec
INSERT INTO entry_accounts (entry_id, account_id) VALUES (?, ?);

-- name: AddEntryPaymentMethod :exec
INSERT INTO entry_payment_methods (entry_id, payment_method_id) VALUES (?, ?);

-- name: AddEntrySupplier :exec
INSERT INTO entry_suppliers (entry_id, supplier_id) VALUES (?, ?);

-- name: AddEntryFile :exec
INSERT INTO entry_attachments (entry_id, attachment_id, role) VALUES (?, ?, ?);

-- name: RemoveEntryTable :exec
DELETE FROM entry_tables WHERE entry_id = ?;

-- name: RemoveEntryAccount :exec
DELETE FROM entry_accounts WHERE entry_id = ?;

-- name: RemoveEntryPaymentMethod :exec
DELETE FROM entry_payment_methods WHERE entry_id = ?;

-- name: RemoveEntrySupplier :exec
DELETE FROM entry_suppliers WHERE entry_id = ?;

-- name: RemoveEntryFile :exec
DELETE FROM entry_attachments WHERE entry_id = sqlc.arg(entry_id) AND attachment_id = sqlc.arg(attachment_id);

-- name: AddDecision :exec
INSERT INTO entry_decisions (entry_id, action, user_id, at, reason) VALUES (?, ?, ?, ?, ?);

-- name: RejectionsOf :many
-- The reasons the entries named, a JSON list of the project's own ids, were rejected, in the order given (#87). Each entry's decisions are found
-- through its own id; the + keeps SQLite from reading every rejection of every project for each entry instead (findings row 515: 10,000 entries
-- among 4,000 rejections, 17 s to 7 ms).
SELECT entry_decisions.entry_id, entry_decisions.reason FROM json_each(sqlc.arg(entries)) AS named
CROSS JOIN entry_decisions ON entry_decisions.entry_id = named.value WHERE +entry_decisions.action = sqlc.arg(rejected_by) ORDER BY entry_decisions.id;

-- name: RemoveDecisions :exec
DELETE FROM entry_decisions WHERE entry_id = ?;

-- name: NotificationsAbout :many
SELECT notification_id FROM notification_entries WHERE entry_id = ?;

-- name: RemoveNotification :exec
DELETE FROM notifications WHERE id = ?;

-- name: RemoveNotificationEntry :exec
DELETE FROM notification_entries WHERE notification_id = ?;

-- name: AddNotificationEntry :exec
INSERT INTO notification_entries (notification_id, entry_id) VALUES (?, ?);

-- name: HoldersOf :many
-- Who holds a permission in a project, each told of what waits for it; the AddNotification query leaves out whoever is inactive there (UC-007 R5).
SELECT user_id FROM project_permissions WHERE project_id = sqlc.arg(project_id) AND permission = sqlc.arg(permission)
ORDER BY id;

-- name: ProjectSuppliers :many
-- A project's suppliers, as an entry's facts name them (#87): what the supplier screens count for each is not read.
SELECT * FROM suppliers WHERE project_id = ?;

-- name: UserNames :many
SELECT id, display_name FROM users;

-- name: HistoryOfLogin :many
-- Every History line of one login, newest first: what my history reads (UC-069 R9), so no other login's line can reach it.
SELECT * FROM history WHERE table_name = 'Users' AND record_id = ? ORDER BY id DESC;

-- name: HistoryBefore :many
-- The newest take of a project's History lines older than before, newest first: a history screen reads its page a batch at a time (#87), and
-- only the project's lines, so no line of another project can reach it (D11).
SELECT * FROM history WHERE project_id = sqlc.arg(project_id) AND id < sqlc.arg(before) ORDER BY id DESC LIMIT sqlc.arg(take);

-- name: RequestTables :many
-- The tables one request wrote in a project's History, each with whether it added a record of it: what the project history needs of a request a
-- batch holds only part of (UC-069 R2, #87), read from its index rather than its lines, as a project file's load writes thousands (redix-api #232
-- point 7). A line written before History kept a trace id (D3) is of the request its moment and person name.
SELECT table_name, CAST(max(action = 'Create') AS INTEGER) AS added FROM history
WHERE project_id = sqlc.arg(project_id) AND trace_id = sqlc.arg(trace_id) AND (sqlc.arg(trace_id) <> '' OR (at = sqlc.arg(at) AND user_id = sqlc.arg(user_id)))
GROUP BY table_name;

-- name: HistoryOfRecords :many
-- Every line of a project's History about the records named, a JSON list of [table, id] pairs, oldest first: what History knows of them,
-- each record looked up through the index on table and record; CROSS JOIN keeps that order whatever SQLite's statistics say (#87).
SELECT history.* FROM json_each(sqlc.arg(records)) AS named CROSS JOIN history
    ON history.table_name = json_extract(named.value, '$[0]') AND history.record_id = json_extract(named.value, '$[1]')
WHERE history.project_id = sqlc.arg(project_id)
ORDER BY history.id;

-- name: LastChangeOf :one
-- The id of the newest of a project's History lines about the records named, a JSON list of [table, id] pairs, 0 for none: an entry's last change,
-- its parts' lines included, each record looked up through the index on table and record (the owner, 28 Dec 2026).
SELECT CAST(coalesce(max(history.id), 0) AS INTEGER) FROM json_each(sqlc.arg(records)) AS named CROSS JOIN history
    ON history.table_name = json_extract(named.value, '$[0]') AND history.record_id = json_extract(named.value, '$[1]')
WHERE history.project_id = sqlc.arg(project_id);

-- name: DeletedAccountsOf :many
-- The History lines of a project's accounts deleted: the names the account history shows for them (#87). The deletions are found through the
-- index on action, few as they are; the + keeps SQLite from walking every line of the project through its index instead (12.9 ms to 0.01 ms).
SELECT * FROM history WHERE +project_id = ? AND table_name = 'Accounts' AND action = 'Delete';

-- name: TransfersOf :many
SELECT * FROM transfers WHERE project_id = ?;

-- name: ReconciliationBalancesOf :many
SELECT reconciliation_balances.* FROM reconciliation_balances JOIN reconciliations ON reconciliations.id = reconciliation_balances.reconciliation_id
WHERE reconciliations.project_id = ?;

-- name: DecisionsOf :many
-- The decisions on the project's entries named, a JSON list of ids, in the order made: those a batch of History lines is about, each read through
-- its entry's key, whatever the project's size (#87).
SELECT entry_decisions.* FROM json_each(sqlc.arg(entries)) AS named
CROSS JOIN entry_decisions ON entry_decisions.entry_id = named.value JOIN entries ON entries.id = entry_decisions.entry_id
WHERE entries.project_id = sqlc.arg(project_id) ORDER BY entry_decisions.id;

-- name: EntriesNamed :many
-- The project's entries named, a JSON list of ids, but those removed (redix-api #119): those a batch of History lines is about, each read through
-- its key, whatever the project's size (#87).
SELECT entries.* FROM json_each(sqlc.arg(entries)) AS named CROSS JOIN entries ON entries.id = named.value
WHERE entries.project_id = sqlc.arg(project_id) AND entries.status <> sqlc.arg(removed);

-- name: ArabicWord :one
SELECT translations.value FROM translations JOIN translation_keys ON translation_keys.id = translations.translation_key_id
WHERE translation_keys.key = ? AND translations.language = 'ar';

-- name: RegisterNames :many
-- The names a report's list columns choose from, each under what a column holding it holds (lk_column_holds): the project's suppliers and accounts
-- by name, its payment methods in their order.
SELECT CAST(sqlc.arg(supplier) AS INTEGER) AS register, suppliers.name, 0 AS place FROM suppliers WHERE suppliers.project_id = sqlc.arg(project_id)
UNION ALL SELECT CAST(sqlc.arg(account) AS INTEGER), accounts.name, 0 FROM accounts WHERE accounts.project_id = sqlc.arg(project_id)
UNION ALL SELECT CAST(sqlc.arg(payment_method) AS INTEGER), payment_methods.name, payment_methods.sort_order FROM payment_methods WHERE payment_methods.project_id = sqlc.arg(project_id)
ORDER BY 1, 3, 2 COLLATE names;

-- name: EntryTablesOf :many
-- The table of each entry named, a JSON list of the project's own ids (#106 G1, #87).
SELECT entry_tables.* FROM json_each(sqlc.arg(entries)) AS named CROSS JOIN entry_tables ON entry_tables.entry_id = named.value;

-- name: TableOfEntry :one
SELECT table_id FROM entry_tables WHERE entry_id = sqlc.arg(entry_id);

-- name: SuppliersOfEntry :many
-- The supplier an entry names; none for an entry that names none, as a contract's payment (redix-api #197).
SELECT entry_suppliers.supplier_id FROM entry_suppliers WHERE entry_suppliers.entry_id = sqlc.arg(entry_id);

-- name: EntryHiddenFrom :one
-- Whether the entry's table is unticked for the person, so they are not told of it (#106 R11).
SELECT EXISTS (SELECT 1 FROM entry_tables WHERE entry_tables.entry_id = sqlc.arg(entry_id) AND entry_tables.table_id IN (
    SELECT table_id FROM unseen_tables WHERE unseen_tables.user_id = sqlc.arg(user_id) AND unseen_tables.project_id = sqlc.arg(project_id))) AS hidden;

-- name: EntriesTicking :many
-- The entries in the tables that tick a column: what removing the column takes its value off, or leaves as it was (redix-api #193 R7, D2,
-- redix-api #196 G3).
SELECT entries.* FROM table_columns JOIN entry_tables ON entry_tables.table_id = table_columns.table_id JOIN entries ON entries.id = entry_tables.entry_id
WHERE table_columns.column_id = sqlc.arg(column_id) ORDER BY entries.id;

-- name: EntriesOfTable :many
-- The entries in a table: what unticking a column of it takes the column's value off (redix-api #196 G1).
SELECT entries.* FROM entry_tables JOIN entries ON entries.id = entry_tables.entry_id WHERE entry_tables.table_id = sqlc.arg(table_id) ORDER BY entries.id;
