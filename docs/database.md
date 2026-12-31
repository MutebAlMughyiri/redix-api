[Documentation](README.md) › Database

# Database

Every table, column, key and relation of the REDIX database on SQLite, as Go's migrations leave it (`go-backend/internal/db/migrations`: release 1's 74 steps as one baseline, 00074, then 00075 to 00127, the last to change a table being 00127, which indexed each person's unread notices, 31 Dec 2026). It was read from a database migrated from scratch, through SQLite's own catalog. When a migration changes the tables, this page changes in the same commit.

## What every table shares

| Rule | In the database |
| --- | --- |
| Every table is STRICT | A value of the wrong type is refused, and a text column's length is a `CHECK`, as the column's limit was on SQL Server |
| Names are snake_case (G9) | `project_id`, `vat_number`; the app and the API's JSON keep their camelCase names |
| No row version (N5) | SQLite writes one transaction at a time, so no row needs one |
| No column is NULL | An optional value is an empty value of its own type: `''`, `0`, `00000000-0000-0000-0000-000000000000` (none), or `1900-01-01T00:00:00.0000000Z` for a moment that has not happened; an optional id that names a row is a row in a link table, so it has its foreign key: `notification_entries`, `item_categories`, `entry_accounts`, `entry_suppliers` (findings row 214) |
| Ids are UUIDs made in code | `TEXT`, version 7 (time-ordered), never made by the database; `history.id` and `entry_decisions.id` are `INTEGER` keys SQLite numbers in the order rows are written, and a lookup table's `id` is its enum's number |
| Times | `TEXT`, ISO 8601 in UTC with seven decimals (G10), so they sort as they happened; a date is `TEXT` `yyyy-mm-dd` |
| Money | `INTEGER` ten-thousandths (N6), so four decimals stay exact, rounded only in totals (BR-13) |
| Free JSON | `TEXT` holding JSON: an entry's column values, a report's snapshot, a History row's before and after |
| An enum column points at its lookup table | It stores the member's number, `INTEGER`, with a foreign key to `lk_{enum}.id`; `history.action` stores the name, with its foreign key to `lk_history_action.name`, so no History row changed |
| A foreign key never deletes for you | `NO ACTION`, except where a row only exists inside its owner: `account_custodians.account_id`, `devices.user_id`, `email_choices.user_id`, `notification_entries.notification_id`, `notification_requests.notification_id`, `push_tokens.device_id`, `reconciliation_balances.reconciliation_id`, `translations.translation_key_id`, `units.project_id`, `unticked_tables.table_id` cascade |
| History is never changed | Triggers refuse an update or a delete of a `history` row (AC-21.1, `KeepTheHistoryTest.noRecordOfTheTrailCanBeChangedOrDeletedByAnyone`) |
| A change to what a person may do is counted on them | Triggers add one to `users.access_changes` of the person a row of `system_permissions`, `project_permissions`, `inactive_members` or `unticked_tables` names when it is added, changed or removed, and of each member of a project whose `status` changes, whatever code writes it, a cascade included (redix-api #120 R6, migration 00123) |

51 tables hold the business, 15 are lookup tables, and `goose_db_version` is goose's list of the migrations applied.

## Core and project tables

One SQLite file holds every project (N9), each kept apart by its id and its people's permissions; a database of each project's own was dropped (the owner, 15 Dec 2026, redix-api #123), since SQLite has none a manager could point to. Every table is a project's, and its rows travel in the project's archive, or shared, with its reason; the lookups, `lk_`, are shared too. `archive.tables` and `archive.shared` place them, and the server refuses to start on a database holding a table placed in neither, naming it (AC-58.7).

| Side | Tables |
| --- | --- |
| A project's, in its archive (40) | account_custodians, accounts, attachments, categories, column_choices, contract_attachments, contracts, documents, entries, entry_accounts, entry_attachments, entry_decisions, entry_payment_methods, entry_suppliers, entry_tables, history, inactive_members, item_categories, item_tables, items, join_requests, notification_entries, notification_requests, notifications, payment_method_accounts, payment_methods, periodic_reports, permission_requests, project_columns, project_permissions, project_role_names, project_time_zones, projects, reconciliation_balances, reconciliations, suppliers, table_columns, transfers, units, unticked_tables |
| Shared (13, and the lookups) | config_values, devices, email_choices, google_codes, goose_db_version, push_tokens, sent_codes, sqlite_sequence, system_permissions, translation_keys, translations, user_default_projects, users |

## Lookup tables

One per enum the database stores, named `lk_{enum}`: `id` is the member's number (the primary key), `name` the member's name (unique); `lk_time_zone` holds only the names of the time zones a project may take. Their rows are seeded by the migrations, so a new database starts with them. A member no code writes anymore stays while old rows hold it, such as `Reverse` in `lk_history_action`.

| Lookup table | `id` type | Held by |
| --- | --- | --- |
| [lk_account_type](#lk_account_type) | INTEGER | `accounts.type` |
| [lk_column_holds](#lk_column_holds) | INTEGER | `project_columns.holds` |
| [lk_entry_attachment_role](#lk_entry_attachment_role) | INTEGER | `entry_attachments.role` |
| [lk_entry_decision_action](#lk_entry_decision_action) | INTEGER | `entry_decisions.action` |
| [lk_entry_kind](#lk_entry_kind) | INTEGER | `entries.kind` |
| [lk_entry_status](#lk_entry_status) | INTEGER | `entries.status` |
| [lk_history_action](#lk_history_action) | TEXT, by name | `history.action` |
| [lk_side](#lk_side) | INTEGER | `items.side`, `categories.side` |
| [lk_movement_type](#lk_movement_type) | INTEGER | `entries.movement` |
| [lk_permission_request_status](#lk_permission_request_status) | INTEGER | `permission_requests.status`, `join_requests.status` |
| [lk_notification_kind](#lk_notification_kind) | INTEGER | `notifications.kind` |
| [lk_project_status](#lk_project_status) | INTEGER | `projects.status` |
| [lk_push_service](#lk_push_service) | INTEGER | `push_tokens.service` |
| [lk_supplier_status](#lk_supplier_status) | INTEGER | `suppliers.status` |
| [lk_time_zone](#lk_time_zone) | TEXT | `project_time_zones.time_zone` |

### lk_account_type

| id | name | Meaning |
| --- | --- | --- |
| 0 | Bank | A bank account (حساب بنكي). |
| 1 | CashCustody | Cash held by one person (عهدة نقدية). |

### lk_column_holds

What a column of a project holds: the first five and Toggle are values kept under its key, the rest facts of the entry kept in its own place, one column of each in a project (redix-api #193 R8, #196 G4).

| id | name | Meaning |
| --- | --- | --- |
| 0 | Text | A text |
| 1 | Number | A number |
| 2 | Money | An amount of money |
| 3 | Date | A date |
| 4 | List | A choice of the column's own list (redix-api #196 D4) |
| 5 | EntryDate | The entry's date, which every table has |
| 6 | EntryAmount | The entry's amount, which every table has |
| 7 | Description | The entry's description, which every table has (redix-api #196 R7) |
| 8 | Supplier | The entry's supplier |
| 9 | Account | The account it moves, which every table has (redix-api #193 R60) |
| 10 | PaymentMethod | The method it was paid by |
| 11 | Agreement | Inside or outside its contract |
| 12 | File | The entry's file |
| 13 | Movement | Its movement type, added or taken out, which a table asks or not (redix-api #211 D2) |
| 14 | Toggle | On or off, kept as `true` under its key when on (redix-api #211 D9) |

### lk_entry_attachment_role

| id | name | Meaning |
| --- | --- | --- |
| 0 | Invoice | The invoice (FR-09). |
| 1 | Receipt | A receipt voucher. |
| 2 | Other | Anything else. |

### lk_entry_decision_action

| id | name | Meaning |
| --- | --- | --- |
| 0 | Submit | Sent for approval. |
| 1 | Approve | Approved: it counts. |
| 2 | Reject | Refused, saying why. |

### lk_entry_kind

| id | name | Meaning |
| --- | --- | --- |
| 0 | Purchase | A purchase from a supplier (FR-08). |
| 1 | ContractorPayment | A payment to a contractor (FR-12). |
| 2 | Revenue | Revenue: money that comes in, or, its movement type Minus, goes out (redix-api #211 D7). |
| 3 | PartnersEquity | Capital of the partners in «رأس المال»: put in, or, its movement type Minus, taken out; never revenue (redix-api #226 R4). |
| 4 | Distribution | A payout of «توزيعات الأرباح», kept as typed and taken out of its account, as an expense is; below zero, «مرتجع» ticked, it came back (the owner, 27 Dec 2026, migration 00103). |

### lk_entry_status

| id | name | Meaning |
| --- | --- | --- |
| 0 | Draft | Saved by who entered it, and seen and handled by nobody else until it is sent (BR-42). |
| 1 | PendingApproval | Sent, and waiting for Finance. |
| 2 | Approved | Approved: it counts. |
| 3 | Rejected | Refused, saying why. |
| 4 | Removed | Removed after approval by whoever holds `RemoveApprovedEntries` (redix-api #119): kept in the database with its history, and read by no list and no figure. |

### lk_history_action

| id | name | Meaning |
| --- | --- | --- |
| 0 | SignIn | A user signed in on a new device with a code (UC-002). |
| 1 | SignOut | A user signed out of a device (UC-062). |
| 5 | Create | A project manager created a user (UC-008), or an email no account held signed in first (UC-002), Finance added a unit (UC-006), a contract (UC-020) or an account, someone saved an entry as a draft, or the parts of a new entry (UC-022), or moved money between two accounts (redix-app #89). |
| 6 | Update | A user's name, mobile or email was changed (UC-007, UC-010), an account (UC-015), or a contract amended (UC-020). |
| 8 | Disable | A user, a contract or an account was disabled (UC-007, UC-020, redix-app #89). |
| 9 | Enable | A disabled user, contract or account was enabled (UC-007, UC-020, redix-app #89). |
| 12 | RegisterProject | A project was registered, and waits for the admin (UC-066). |
| 13 | ApproveProject | The admin let a registered project in (UC-066). |
| 14 | Approve | Finance approved an entry, so it counts (UC-032). |
| 15 | Reject | Finance rejected an entry, saying why (UC-032). |
| 16 | RejectProject | The admin refused a registered project, saying why (UC-066). |
| 17 | TurnOnBiometrics | A user turned on fingerprint or face on a phone, so its session no longer times out (UC-011). |
| 18 | TurnOffBiometrics | A user turned off fingerprint or face on a phone, so its session times out again (UC-011). |
| 19 | Submit | An entry was sent for approval (UC-022). |
| 20 | Attach | A file was kept, or linked to a contract (UC-021). |
| 21 | CloseProject | A project was closed, which cannot be undone (UC-006). |
| 22 | Delete | A unit, a document, an account nothing named or an entry was deleted (redix-api #96, redix-app #89), or an approved entry removed softly (redix-api #119). |
| 23 | Restore | An approved entry removed softly was brought back, the undo of its removal (redix-api #119). |
| 25 | Archive | A project's archive was taken, by whom (UC-073 R15). |
| 26 | Retrieve | A project was retrieved from an archive: one line standing for every row it put back, naming when the archive was taken (UC-073 D9). |
| 27 | SignInByFingerprint | A session that had ended unused was opened again by the phone's fingerprint or face (UC-011, redix-api #190 R8). |
| 28 | SignInByGoogle | A user signed in with the Google account holding their email (UC-002, redix-api #190 R20). |
| 29 | Give | A person was given a permission or a table in a project, «منح» (UC-008, UC-009); AssignProject (10) until 27 Dec 2026 (findings row 625). |
| 30 | Take | A person's permission or table in a project was taken, «سحب» (UC-008, UC-009); RemoveProject (11) until 27 Dec 2026 (findings row 625). |

### lk_side

An item's or a main category's side of the summary (redix-api #193 R21, findings row 610), named `lk_item_type` before redix-api #226.

| id | name | Meaning |
| --- | --- | --- |
| 0 | Expenses | What is spent. |
| 1 | Revenue | What comes in from sales and refunds, never the partners' money (redix-api #226 A3). |
| 2 | PartnersEquity | The partners' equity: the two built-in items alone, never a main category (redix-api #226 D0). |

### lk_movement_type

An entry's «نوع الحركة», kept as chosen (redix-api #211 D8).

| id | name | Meaning |
| --- | --- | --- |
| 0 | None | Not chosen, or its table does not ask it. |
| 1 | Plus | «إضافة مبلغ». |
| 2 | Minus | «سحب مبلغ». |

### lk_notification_kind

| id | name | Meaning |
| --- | --- | --- |
| 0 | EntrySubmitted | An entry was sent, and waits for a decision. |
| 1 | EntryApproved | The author's entry was approved. |
| 2 | EntryRejected | The author's entry was rejected. |
| 3 | ProjectApproved | The admin let the manager's project in. |
| 4 | ProjectRejected | The admin refused the manager's project. |
| 5 | PermissionRequested | Someone asked to change their permissions; told to whoever approves the project's permission requests (redix-api #112, #208). |
| 6 | PermissionRequestApproved | The person's permission request was approved (redix-api #112). |
| 7 | PermissionRequestRejected | The person's permission request was refused, with its reason (redix-api #112). |
| 8 | JoinRequested | Someone asked to join the project by its UUID; told to whoever approves the project's join requests (redix-api #202, #208). |
| 9 | JoinRequestApproved | The person's request to join was approved, and they are in the project (redix-api #202). |
| 10 | JoinRequestRejected | The person's request to join was refused; it names no project, the person never having been let in (redix-api #202 G6). |
| 11 | AddedToProject | The person was added to the project by New user, and is welcomed, by email too (redix-api #124) and on their linked Telegram (redix-api #219). |
| 12 | ProjectRegistered | A project was registered and waits for the admin's approval; told to the admins (UC-066, the owner, 28 Dec 2026). |
| 13 | EntryRemoved | The author's approved entry was removed (UC-036, the owner, 28 Dec 2026). |
| 14 | PermissionsChanged | A manager ticked or unticked one of the person's permissions; told once until read (UC-036, the owner, 28 Dec 2026). |
| 15 | RemovedFromProject | The person was taken out of the project, the last they are told of it (UC-036, the owner, 28 Dec 2026). |

### lk_permission_request_status

| id | name | Meaning |
| --- | --- | --- |
| 0 | Waiting | Asked, not decided; one per person per project. |
| 1 | Approved | Applied as ticking is. |
| 2 | Rejected | Refused, with its reason. |

### lk_project_status

| id | name | Meaning |
| --- | --- | --- |
| 0 | Active | Entries are recorded and approved. |
| 1 | Finished | Finished: read-only, with its reports still available (AC-04.1). |
| 2 | PendingApproval | Registered, and waiting for the admin; no permission counts in it yet (BR-34). |
| 3 | Rejected | The admin refused it, saying why; no permission counts in it (BR-34). |

### lk_push_service

How a phone is reached (redix-api #53 R2, D7).

| id | name | Meaning |
| --- | --- | --- |
| 0 | Firebase | Firebase Cloud Messaging, on a phone with Google's services. |
| 1 | Huawei | Huawei Push Kit, on a phone without them. |

### lk_supplier_status

| id | name | Meaning |
| --- | --- | --- |
| 0 | Approved | In the register, for anyone to use. |
| 1 | PendingApproval | Added from the field: it waits for the first expense on it to be approved (BR-30). |

### Not a lookup table yet: Permission

`project_permissions.permission` and `system_permissions.permission` store a permission by name, which a CHECK holds to the names below; `project_permissions` was rebuilt by the release 1 baseline (00074) when `SeeProjectHistory`, `ManageProjectFiles` and the 78 of redix-api #208 joined, by 00093 for the two of the partners' equity (redix-api #226 D9) by 00094 for `DeleteItems` (the owner, 26 Dec 2026) and by 00100 for `DeleteContracts` and `RemoveUsers` (the owner, 27 Dec 2026), and `system_permissions` by 00081 and 00089 to hold the server-wide ones alone, `ApproveProjects`, `ChangeVatRate` (redix-api #198) and `SeeMonitoring` (redix-api #151), since SQLite cannot change a CHECK in place. In Go, `access.All` holds them, in the order a list of them is shown, a new one last. History keeps a permission given or taken by its name, as these columns do, so a line still reads after its permission is retired; migration 00076 rewrote the lines that kept a number, its place in `access.All` then (findings row 551). They have no lookup table, because redix-api #120 replaces them with a true/false column per permission. Their names:

| Name | Meaning |
| --- | --- |
| ApproveProjects | Sees the registered projects, and approves or rejects them (BR-29, BR-34). |
| ReadProject | Being in one project: its name, More info, the pickers Add entry reads, asking for permissions; each screen besides needs its own see permission (BR-31, redix-api #208 R3). |
| AddSupplier | Adds a supplier to one project's register; without `ApproveSuppliers` it waits for approval (FR-44, BR-30, redix-api #208). |
| ChargeAnyAccount | Spends from any active account of one project; without it, only from those the user holds (BRS open question 4). The entry use cases refuse the rest. |
| RecordEntries | Records a purchase or a contractor payment in one project's ledger (FR-08, FR-12). |
| ManageAnyEntry | Changes, sends again and deletes an entry someone else sent in one project, before approval; without it, only one's own (UC-028). Never someone else's draft (BR-42). |
| DeleteEntries | Deletes an entry of one project that is not approved: one's own draft or rejected entry, or with `manage_any_entry` anyone's sent entry or one waiting (UC-033, BR-42). |
| RemoveApprovedEntries | Removes an approved entry of one project softly (redix-api #119): it leaves every list and figure as if never approved, and stays in the database with its history. |
| ApproveEntries | Approves one entry waiting in one project, or the selected ones; the list, rejecting and the history each need their own (FR-18, redix-api #208 R3). |
| SeeReports | «يرى التقارير الدورية»: opens one project's Reports screen, its periodic reports, whichever tables the person sees (findings row 498); the other reports each need their own (redix-api #131, #208 R3). |
| GenerateReports | «إصدار التقارير الدورية»: issues one project's next periodic report; the files need `DownloadReports` (redix-api #131, #208 R3). |
| SeeProjectHistory | «يرى سجل المشروع»: reads one project's history, every action in it, each line only for whoever may see its record (UC-069). |
| SeeSummary | The home summary's figures: surplus, completion, the balances' difference, totals by category (redix-api #208 R3). |
| SeeOthersEntries | Others' entries in the entries list and Latest entries, of the tables one sees; one's own always show (redix-api #208 R3). |
| RecordRevenue | Record and change one's own revenue entry (redix-api #208 R3). |
| SendEntries | Send a draft for approval (redix-api #208 R3). |
| DescribeEntries | Write a recorded entry's description (redix-api #208 R3). |
| AttachInvoices | An entry's invoice file (redix-api #208 R3). |
| RestoreEntries | Bring a removed entry back (redix-api #208 R3). |
| SeeApprovals | The waiting list, and the waiting count on home (redix-api #208 R3). |
| RejectEntries | Reject a waiting entry with its reason (redix-api #208 R3). |
| SeeApprovalHistory | Who approved or rejected what, and when (redix-api #208 R3). |
| SeeAccounts | Accounts, their balances, the last balances check (redix-api #208 R3). |
| SeeAccountHistory | Every movement of one account (redix-api #208 R3). |
| AddAccounts | A bank account or a cash custody (redix-api #208 R3). |
| EditAccounts | Name, custodian (redix-api #208 R3). |
| DisableAccounts | Disable and enable accounts (redix-api #208 R3). |
| DeleteAccounts | An account nothing used (redix-api #208 R3). |
| TransferMoney | Transfer between accounts (redix-api #208 R3). |
| ReconcileAccounts | Record the actual balances (also needs every table) (redix-api #208 R3). |
| SeeSuppliers | The suppliers' register and their VAT numbers (redix-api #208 R3). |
| EditSuppliers | Edit suppliers (redix-api #208 R3). |
| DisableSuppliers | Disable and enable suppliers (redix-api #208 R3). |
| ApproveSuppliers | A waiting supplier; one this person adds is approved at once (redix-api #208 R3). |
| SeeContracts | Contracts, their values, what was paid and what remains (redix-api #208 R3). |
| AddContracts | A contract, or a contract table in an item (redix-api #208 R3). |
| EditContracts | Edit contracts (redix-api #208 R3). |
| DisableContracts | Disable and enable contracts (redix-api #208 R3). |
| AttachContractDocuments | Attach contracts' documents (redix-api #208 R3). |
| SeeExpenses | The Expenses screen (redix-api #208 R3). |
| SeeRevenue | The Revenue screen (redix-api #208 R3). |
| SeeItemReports | See items' reports (redix-api #208 R3). |
| SeeContractReports | See contracts' reports (redix-api #208 R3). |
| DownloadReports | The Excel and PDF of every report (redix-api #208 R3). |
| SeeVat | The VAT screen (redix-api #208 R3). |
| DownloadVatStatement | (also needs every table) (redix-api #208 R3). |
| SeeUsers | The people, their permissions and tables; History's lines about people (redix-api #208 R3). |
| AddUsers | Add users (redix-api #208 R3). |
| EditUsers | Name, email, mobile (redix-api #208 R3). |
| GrantPermissions | The project keeps one active holder (redix-api #208 R3). |
| TickTables | Which tables each person sees; the holder sees every table (redix-api #208 R3). |
| NameRoles | Type a role name while adding a person or approving a join request (redix-api #208 D20); renaming one takes EditUsers (the owner, 31 Dec 2026, redix-api #230). |
| DisableUsers | Disable and enable users (redix-api #208 R3). |
| SeePermissionRequests | See permission requests (redix-api #208 R3). |
| ApprovePermissionRequests | Notified of a new one (redix-api #208 R3). |
| RejectPermissionRequests | Reject permission requests (redix-api #208 R3). |
| SeeJoinRequests | See join requests (redix-api #208 R3). |
| ApproveJoinRequests | Notified of a new one (redix-api #208 R3). |
| RejectJoinRequests | Reject join requests (redix-api #208 R3). |
| SeeStructure | The Items and Columns screens (redix-api #208 R3). |
| AddCategories | Add categories (redix-api #208 R3). |
| EditCategories | Name, order (redix-api #208 R3). |
| DisableCategories | Disable and enable categories (redix-api #208 R3). |
| DeleteCategories | Delete categories (redix-api #208 R3). |
| AddItems | Add items (redix-api #208 R3). |
| EditItems | Name, side, category, percentages, the tables' order (redix-api #208 R3). |
| DisableItems | Disable and enable items (redix-api #208 R3). |
| AddTables | Add tables (redix-api #208 R3). |
| EditTables | The columns a table ticks (redix-api #208 R3). |
| DeleteTables | Delete tables (redix-api #208 R3). |
| AddColumns | Add columns (redix-api #208 R3). |
| EditColumns | Name, order, choices (redix-api #208 R3). |
| DeleteColumns | And see where a column is used (redix-api #208 R3). |
| SeePaymentMethods | See payment methods (redix-api #208 R3). |
| AddPaymentMethods | Add payment methods (redix-api #208 R3). |
| EditPaymentMethods | Name (redix-api #208 R3). |
| DisablePaymentMethods | Disable and enable payment methods (redix-api #208 R3). |
| DeletePaymentMethods | Delete payment methods (redix-api #208 R3). |
| EditProject | Name, description, location, time zone (redix-api #208 R3). |
| AddUnits | Add units (redix-api #208 R3). |
| EditUnits | Name (redix-api #208 R3). |
| DeleteUnits | Delete units (redix-api #208 R3). |
| CloseProject | Close the project (redix-api #208 R3). |
| SeeDocuments | The project's documents, to open and download (redix-api #208 R3). |
| AddDocuments | Add documents (redix-api #208 R3). |
| DeleteDocuments | Delete documents (redix-api #208 R3). |
| ExportProjectFile | Export the project file (redix-api #208 R3). |
| ImportProjectFile | Load a project file (redix-api #208 R3). |
| ArchiveProject | Archive the project (redix-api #208 R3). |
| RetrieveProject | Retrieve the project (redix-api #208 R3). |
| ChangeVatRate | Changes the VAT rate, one per server, on the web in Settings › VAT rate; server-wide, as ApproveProjects is, and given to its holders (redix-api #198 R7, D2). |
| SeeMonitoring | Opens the server's monitoring, Grafana, from the web's Shared settings › Monitoring; server-wide, as ApproveProjects is, and given to its holders (redix-api #151 D12). |
| RecordPartnersEquity | Record and change one's own entry of «رأس المال» or «توزيعات الأرباح»; given by 00093 to whoever recorded revenue (redix-api #226 D9). |
| SeePartnersEquity | The screens of «رأس المال» and «توزيعات الأرباح»; given by 00093 to whoever saw revenue (redix-api #226 D9). |
| DeleteItems | Delete an item holding no table, never a built-in one; given by 00094 to whoever deleted categories (the owner, 26 Dec 2026). |
| DeleteContracts | Delete a contract table holding no entry; given by 00100 to whoever edited contracts (the owner, 27 Dec 2026, findings row 668). |
| RemoveUsers | Take a person out of the project; given by 00100 to whoever granted permissions (the owner, 27 Dec 2026, findings row 669). |

### lk_time_zone

The time zones a project may take (redix-app #107), seeded from `internal/zones` (redix-api #87); `project_time_zones.time_zone` points at a name.

| name |
| --- |
| Africa/Cairo |
| America/Los_Angeles |
| America/New_York |
| Asia/Amman |
| Asia/Bahrain |
| Asia/Dhaka |
| Asia/Dubai |
| Asia/Karachi |
| Asia/Kolkata |
| Asia/Kuwait |
| Asia/Manila |
| Asia/Muscat |
| Asia/Qatar |
| Asia/Riyadh |
| Asia/Shanghai |
| Europe/Istanbul |
| Europe/London |
| Europe/Paris |

## The lookups and the columns that hold them

```mermaid
erDiagram
    lk_project_status ||--o{ projects : "status"
    lk_side ||--o{ items : "side"
    lk_side ||--o{ categories : "side"
    lk_column_holds ||--o{ project_columns : "holds"
    lk_supplier_status ||--o{ suppliers : "status"
    lk_entry_kind ||--o{ entries : "kind"
    lk_entry_status ||--o{ entries : "status"
    lk_entry_decision_action ||--o{ entry_decisions : "action"
    lk_entry_attachment_role ||--o{ entry_attachments : "role"
    lk_account_type ||--o{ accounts : "type"
    lk_history_action ||--o{ history : "action"
    lk_notification_kind ||--o{ notifications : "kind"
    lk_notification_kind ||--o{ email_choices : "kind"
    lk_push_service ||--o{ push_tokens : "service"
    lk_permission_request_status ||--o{ permission_requests : "status"
    lk_time_zone ||--o{ project_time_zones : "time_zone"
```

## People and projects

Who signs in, the projects, and who may do what in each.

```mermaid
erDiagram
    users ||--o{ devices : "user_id"
    devices ||--o| push_tokens : "device_id"
    users ||--o{ email_choices : "user_id"
    users ||--o{ system_permissions : "user_id"
    projects ||--o{ units : "project_id"
    projects ||--o{ project_permissions : "project_id"
    users ||--o{ project_permissions : "user_id"
    projects ||--o{ project_role_names : "project_id"
    users ||--o{ project_role_names : "user_id"
    projects ||--o{ user_default_projects : "project_id"
    users ||--o{ user_default_projects : "user_id"
    projects ||--o{ inactive_members : "project_id"
    users ||--o{ inactive_members : "user_id"
    projects ||--o| project_time_zones : "project_id"
    projects ||--o{ permission_requests : "project_id"
    users ||--o{ permission_requests : "user_id"
    projects ||--o{ join_requests : "project_id"
    users ||--o{ join_requests : "user_id"
    lk_permission_request_status ||--o{ join_requests : "status"
```

### users

Everyone who signs in to REDIX.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| display_name | TEXT (at most 100) | not null |  |  |
| mobile | TEXT (at most 20) | not null |  |  |
| created_at | TEXT (a UTC moment) | not null |  |  |
| email | TEXT | not null |  |  |
| telegram_chat | INTEGER (0 while none is linked) | not null |  |  |
| language | TEXT (`ar` or `en`, `ar` by default) | not null |  |  |
| email_is_proven | INTEGER (0 or 1, 0 by default) | not null |  |  |
| number_of_rows | INTEGER (above 0, 10 by default) | not null |  |  |
| access_changes | INTEGER (0 at first) | not null |  |  |

Unique: the key; `email`; `mobile` where `mobile<>''`.

`telegram_chat` is the person's Telegram chat, where a sign-in code for their mobile is sent (redix-api #215). `number_of_rows` is how many rows each of the person's lists answers at a time when no `take` is sent, 50 at most, kept in Settings (redix-api #235 R9 to R11, migration 00122). `access_changes` is how many times what the person may do has changed, which the triggers above count: the server keeps their access while it stands (redix-api #120 D1, R6, migration 00123). `language` is the one the person last signed in with, their emails' language; `email_is_proven` is 1 once a code to `email` or Google signed them in, or they confirmed it in My email, and 0 again when `email` changes: until then only the welcome is mailed to it (redix-api #124 R10, D11).

### devices

The phones signed in, one per sign-in, each with its refresh token's hash.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| user_id | TEXT (UUID) | not null | FK | `users.id` (cascade delete) |
| refresh_token_hash | TEXT (at most 64) | not null |  |  |
| refresh_expires_at | TEXT (a UTC moment) | not null |  |  |
| is_revoked | INTEGER (0 or 1) | not null |  |  |
| uses_biometrics | INTEGER (0 or 1) | not null |  |  |
| last_seen_at | TEXT (a UTC moment) | not null |  |  |
| install | TEXT (at most 64) | not null |  |  |
| previous_refresh_token_hash | TEXT (at most 64) | not null, '' until the first renewal |  |  |

Unique: `refresh_token_hash`.

Other indexes: `user_id`; `previous_refresh_token_hash`.

`previous_refresh_token_hash` is the token the last renewal replaced: renewing with it renews as the current one does, so a reply that was lost, or a second renewal at the same moment, never signs the person out (findings row 688, migration 00106).

### push_tokens

The push token of a phone signed in, one per device, with the service it was handed by and the language its app is set to, which its pushes are written in (redix-api #53 D6, D7). It goes with its device; the same token kept by another device moves there, the phone signed in again (G6); a token its service calls gone is deleted (R6).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| device_id | TEXT (UUID) | not null | PK, FK | `devices.id`, cascade |
| service | INTEGER | not null | FK | `lk_push_service.id` |
| token | TEXT (1 to 4,096) | not null |  |  |
| language | TEXT (ar or en) | not null |  |  |

Unique: `token`.

### email_choices

A person's choice for a kind of notification, kept only where it differs from the kind's default: the welcome and an entry waiting for a decision are mailed until turned off (the owner, 28 Dec 2026), every other kind once turned on (redix-api #124 D7, `Kind.EmailsByDefault`).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| user_id | TEXT (UUID) | not null | PK, FK | `users.id`, cascade |
| kind | INTEGER | not null | PK, FK | `lk_notification_kind.id` |
| by_email | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

### sent_codes

The codes sent in the last day, each kept as its hash (redix-api #190): a sign-in code by email or by Telegram (#215), and the code that confirms a new
email. Named email_codes until migration 00099 (the owner, 27 Dec 2026, findings row 629). an address's latest works once, for 2 minutes and 5 tries. Every ask makes one, however many came before (the owner, 11 Dec 2026).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| address | TEXT (at most 254) | not null |  | The email it went to, or a mobile no account holds, which nothing is mailed to |
| code_hash | TEXT (at most 64) | not null |  |  |
| asked_at | TEXT (a UTC moment) | not null |  |  |
| expires_at | TEXT (a UTC moment) | not null |  |  |
| tries | INTEGER | not null |  |  |
| used_at | TEXT (a UTC moment) | not null |  |  |

Other indexes: `address, asked_at`.

### google_codes

The code Google's return handed the app, kept as its hash bound to the app's challenge, for 2 minutes, gone as it is traded (redix-api #188 R8).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| code_hash | TEXT (at most 64) | not null | PK |  |
| address | TEXT (at most 254) | not null |  | The email Google proved |
| expires_at | TEXT (a UTC moment) | not null |  |  |

### system_permissions

What a user may do across the system: the admin's approving projects, changing the VAT rate (redix-api #198) and opening the monitoring (redix-api #151).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| permission | TEXT (at most 30) | not null |  | no foreign key: a `permission` name, held by the check below (until redix-api #120) |

Unique: `user_id, permission`.

Check: `permission IN ('ApproveProjects', 'ChangeVatRate', 'SeeMonitoring')`, the server-wide permissions alone (migrations 00081 and 00089, redix-api #198, #151).

Triggers `system_permissions_change_access_insert`, `system_permissions_change_access_update` and `system_permissions_change_access_delete`: add one to `users.access_changes` of the person on the row (redix-api #120 R6, migration 00123).

### projects

The real-estate development projects.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| name | TEXT (at most 100) | not null |  |  |
| start_date | TEXT (a date) | not null |  |  |
| status | INTEGER | not null | FK | `lk_project_status.id`: 0 Active, 1 Finished, 2 PendingApproval, 3 Rejected |
| rejection_reason | TEXT (at most 500) | not null |  |  |
| description | TEXT (at most 2000) | not null |  |  |
| last_entry_number | INTEGER | not null |  | The last «رقم القيد» the project gave, 0 before its first entry; moved up by one atomic update as an entry is first kept (redix-api #128, D3) |
| location | TEXT (at most 2000) | not null |  | The real estate's location, one https map link; empty while it has none (redix-api #194, the release 1 baseline (00074)) |

Unique: the key only.

Other indexes: `status`.

Trigger `projects_status_change_access_update`: a changed `status` adds one to `users.access_changes` of each member, each person holding a permission in it (BR-34, redix-api #120 R6, migration 00123).

### project_time_zones

The time zone each project is in (redix-app #107, D1, D3): its entries' today is counted there, every moment staying UTC. A project with no row is in Asia/Riyadh, as every project was before. Its own table, since SQLite adds no column holding a foreign key and a default.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| project_id | TEXT (UUID) | not null | PK FK | `projects.id` |
| time_zone | TEXT | not null | FK | `lk_time_zone.name` |

Unique: the key only.

Other indexes: `time_zone`.

### units

The units of a project, such as الفلة الغربية (FR-04).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` (cascade delete) |
| name | TEXT (at most 100) | not null |  |  |
| sort_order | INTEGER | not null |  |  |

Unique: the key only.

Other indexes: `project_id`.

### project_permissions

Who may do what in which project: one row per permission ticked (FR-36).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| permission | TEXT (at most 30) | not null |  | no foreign key: a `permission` name, held by the check `CK_ProjectPermissions_Permission` (until redix-api #120) |

Unique: `project_id, user_id, permission`.

Other indexes: `user_id`.

Check `CK_ProjectPermissions_Permission`: `(([permission]='generate_reports' OR [permission]='see_reports' OR [permission]='move_money' OR [permission]='approve_entries' OR [permission]='attach_files' OR [permission]='remove_approved_entries' OR [permission]='delete_entries' OR [permission]='manage_any_entry' OR [permission]='record_entries' OR [permission]='charge_any_account' OR [permission]='add_supplier' OR [permission]='manage_settings' OR [permission]='manage_structure' OR [permission]='manage_project' OR [permission]='see_chosen_capital' OR [permission]='see_all_capital' OR [permission]='read_project' OR [permission]='manage_users' OR [permission]='approve_projects') AND [permission]<>'approve_projects')`.

Triggers `project_permissions_change_access_insert`, `project_permissions_change_access_update` and `project_permissions_change_access_delete`: add one to `users.access_changes` of the person on the row (redix-api #120 R6, migration 00123).

### join_requests

A person's request to join an existing project by its UUID, and its decision (UC-075, redix-api #202).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id`, the project asked for |
| user_id | TEXT (UUID) | not null | FK | `users.id`, who asks |
| asked_at | TEXT (moment) | not null |  |  |
| status | INTEGER | not null | FK | `lk_permission_request_status.id` |
| rejection_reason | TEXT (at most 500) | not null |  | why it was refused; empty otherwise |

Unique: `project_id, user_id` where `status` is 0, one waiting request each.

Other indexes: `project_id, status`; `user_id`.

### permission_requests

A person's request to change their own permissions in a project, and its decision (redix-api #112).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| user_id | TEXT (UUID) | not null | FK | `users.id`, who asked |
| gives | TEXT (JSON) | not null |  | the permissions asked for, by name |
| takes | TEXT (JSON) | not null |  | the permissions asked to give up, by name |
| reason | TEXT (at most 500) | not null |  | why |
| asked_at | TEXT (moment) | not null |  |  |
| status | INTEGER | not null | FK | `lk_permission_request_status.id` |
| rejection_reason | TEXT (at most 500) | not null |  | why it was refused; empty otherwise |

Unique: `project_id, user_id` where `status` is 0, one waiting request each.

Other indexes: `project_id, status`; `user_id`; `status`.

### project_role_names

What each person is called in each project, a label only (the owner, 9 Nov 2026).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| role_name | TEXT (at most 50) | not null |  |  |

Unique: `project_id, user_id`.

Other indexes: `user_id`.

### user_default_projects

The project each user chose to land on (FR-37), keyed by the user, as `account_custodians` is by its account (findings row 216).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| user_id | TEXT (UUID) | not null | PK FK | `users.id` |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |

Unique: the key only.

Other indexes: `project_id`.

### inactive_members

Who is inactive in which project (redix-api #126): a row means the person keeps his permissions and entries there and holds none of them until made active again; no row is active.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| user_id | TEXT (UUID) | not null | FK | `users.id` |

Unique: `project_id, user_id`.

Other indexes: `user_id`.

Triggers `inactive_members_change_access_insert`, `inactive_members_change_access_update` and `inactive_members_change_access_delete`: add one to `users.access_changes` of the person on the row (redix-api #120 R6, migration 00123).

## Structure and settings

What a project's entries are recorded against - main categories, items and their tables -, the columns it asks with, and how it pays.

```mermaid
erDiagram
    projects ||--o{ categories : "project_id"
    projects ||--o{ items : "project_id"
    items ||--o| item_categories : "item_id"
    categories ||--o{ item_categories : "category_id"
    items ||--o{ item_tables : "item_id"
    projects ||--o{ project_columns : "project_id"
    project_columns ||--o{ column_choices : "column_id"
    item_tables ||--o{ table_columns : "table_id"
    project_columns ||--o{ table_columns : "column_id"
    projects ||--o{ payment_methods : "project_id"
    payment_methods ||--o{ payment_method_accounts : "payment_method_id"
    accounts ||--o{ payment_method_accounts : "account_id"
    projects ||--o{ unticked_tables : "project_id"
    item_tables ||--o{ unticked_tables : "table_id"
    users ||--o{ unticked_tables : "user_id"
```

### categories

Each project's main categories, each of one side, expenses or revenue, which never changes (FR-39, redix-api #193 R19).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| name | TEXT (at most 100) | not null |  |  |
| sort_order | INTEGER | not null |  |  |
| is_active | INTEGER (0 or 1) | not null |  |  |
| side | INTEGER (0 or 1) | not null | FK | `lk_side.id`: 0 Expenses, 1 Revenue; named `is_revenue` before redix-api #226 |

Unique: the key only.

Other indexes: `project_id`.

### items

Each project's items, its sheets, each on one side (FR-05, FR-38, redix-api #193 R21); in a main category of its side by a row of `item_categories`, or standing alone.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| name | TEXT (at most 100) | not null |  |  |
| side | INTEGER | not null | FK | `lk_side.id`: 0 Expenses, 1 Revenue, 2 PartnersEquity |
| sort_order | INTEGER | not null |  |  |
| is_active | INTEGER (0 or 1) | not null |  |  |
| built_in | INTEGER (0, 1 or 2) | not null |  | Which built-in item it is: 1 «رأس المال», 2 «توزيعات الأرباح», 0 any the owner adds; not 0 exactly on the partners' equity side (redix-api #226 D0, D11) |

Unique: the key only; `project_id` and `built_in` where it is not 0, so a project holds each built-in item once.

Other indexes: `project_id`; `side`.

`shows_table_percentages` went with redix-api #226 D11: «رأس المال» alone shows its tables' shares, always.

### item_categories

The main category an item is in, a row for each item in one; an item with no row stands alone (redix-api #193 R19).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| item_id | TEXT (UUID) | not null | PK FK | `items.id` |
| category_id | TEXT (UUID) | not null | FK | `categories.id` |

Unique: the key only.

Other indexes: `category_id`.

### item_tables

The tables of each item, named ones and contracts in one list, in the order its sheet prints them (redix-api #193 R22); the columns each ticks are rows of `table_columns` (#196 R3). A table with no name shows its item's (R30), a contract's too (redix-api #197 R4). An entry is in one table, so a table holding any is never deleted (G16).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| item_id | TEXT (UUID) | not null | FK | `items.id` |
| name | TEXT (at most 100) | not null |  |  |
| sort_order | INTEGER | not null |  |  |

Unique: the key only.

Other indexes: `item_id`.

### distribution_tables

A partner's table of «توزيعات الأرباح» and the table of «رأس المال» it is for, one each (redix-api #226 D2, D6), chosen again on its Edit (the owner, 26 Dec 2026); a capital table so named is never removed (G3).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| table_id | TEXT (UUID) | not null | PK FK | `item_tables.id`, deleted with it |
| capital_table_id | TEXT (UUID) | not null | FK | `item_tables.id` |

Unique: the key; `capital_table_id`.

### unticked_tables

The tables unticked for each person in each project (redix-api #106): what is kept is what is not seen, so a table added later is seen by everyone. The view `unseen_tables` is the one answer to which tables a person does not see: these rows, and none in a project whose users they manage (#184).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| table_id | TEXT (UUID) | not null | FK | `item_tables.id`, deleted with it |

Unique: `project_id, user_id, table_id`.

Other indexes: `table_id`; `user_id`.

Triggers `unticked_tables_change_access_insert`, `unticked_tables_change_access_update` and `unticked_tables_change_access_delete`: add one to `users.access_changes` of the person on the row (redix-api #120 R6, migration 00123).

### project_columns

Each project's columns, in the one order every table, Add entry and the reports follow (FR-41, redix-api #196 R2, D3): what each holds, never changed, whether reports print it, and its place. An approved project has the four fixed ones, the date, the description, the account and the amount (R7), and the movement type (redix-api #211 D7). The movement type at «سحب مبلغ» and a toggle ticked count the entry's amount × −1, a table ticking one of them at most (findings row 517).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| key | TEXT (at most 50) | not null |  | Drawn at random when the column is made; what an entry keeps its value under |
| name | TEXT (at most 100) | not null |  | One name in every table that ticks it (D5) |
| holds | INTEGER | not null | FK | `lk_column_holds.id`: 0 Text, 1 Number, 2 Money, 3 Date, 4 List, 5 EntryDate, 6 EntryAmount, 7 Description, 8 Supplier, 9 Account, 10 PaymentMethod, 11 Agreement, 12 File, 13 Movement, 14 Toggle |
| show_in_reports | INTEGER (0 or 1) | not null |  |  |
| sort_order | INTEGER | not null |  |  |

Unique: the key; `project_id, holds` where it is a fact of the entry, holds 5 to 13 (G4); `project_id, key`; `project_id, name`.

Other indexes: `holds`.

### column_choices

A list column's own choices, each with whether a new entry is offered it; stopped, never deleted (D4).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| column_id | TEXT (UUID) | not null | FK | `project_columns.id` |
| name | TEXT (at most 100) | not null |  |  |
| sort_order | INTEGER | not null |  |  |
| is_offered | INTEGER (0 or 1) | not null |  |  |

Unique: the key; `column_id, name`.

### table_columns

The columns each table ticks, and whether its entries must give each (redix-api #196 R3, R8); every table has the four fixed ones, the three besides the description required, and a toggle is never required (redix-api #211 R16).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| table_id | TEXT (UUID) | not null | PK FK | `item_tables.id`, deleted with it |
| column_id | TEXT (UUID) | not null | PK FK | `project_columns.id` |
| is_required | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `column_id`.

### payment_methods

The ways each project pays (FR-40).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| name | TEXT (at most 100) | not null |  |  |
| sort_order | INTEGER | not null |  |  |
| is_active | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `project_id`.

### payment_method_accounts

The accounts each payment method pays from (redix-app #109, D1), one row a pair. Every method kept before pays from every account its project has (R4), as an account added later is paid from by every method of its project (D1b), until someone unticks it.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| payment_method_id | TEXT (UUID) | not null | PK FK | `payment_methods.id` |
| account_id | TEXT (UUID) | not null | PK FK | `accounts.id` |

Unique: the key only.

Other indexes: `account_id`.

## Suppliers, contracts and files

Who a project buys from, what its contracts promise, and the files it keeps.

```mermaid
erDiagram
    projects ||--o{ suppliers : "project_id"
    users ||--o{ suppliers : "created_by_user_id"
    item_tables ||--o| contracts : "id"
    projects ||--o{ contracts : "project_id"
    attachments ||--o{ contract_attachments : "attachment_id"
    contracts ||--o{ contract_attachments : "contract_id"
    projects ||--o{ attachments : "project_id"
    users ||--o{ attachments : "uploaded_by_user_id"
    attachments ||--o{ documents : "attachment_id"
    projects ||--o{ documents : "project_id"
    users ||--o{ documents : "uploaded_by_user_id"
```

### suppliers

The supplier register of each project (FR-06).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| name | TEXT (at most 100) | not null |  |  |
| normalized_name | TEXT (at most 100) | not null |  |  |
| vat_number | TEXT (at most 20) | not null |  |  |
| mobile | TEXT (at most 20) | not null |  |  |
| status | INTEGER | not null | FK | `lk_supplier_status.id`: 0 Approved, 1 PendingApproval |
| is_active | INTEGER (0 or 1) | not null |  |  |
| is_general_cash | INTEGER (0 or 1) | not null |  |  |
| created_by_user_id | TEXT (UUID) | not null | FK | `users.id` |

Unique: the key; `project_id, vat_number` where `vat_number<>''`.

Other indexes: `project_id, name`. Those on `created_by_user_id` and `status` were dropped, since no query read them (migration 00124).

### contracts

What each project's contracts promise (FR-07): a table ticked «عقد» (redix-api #193 R24), whose name, item, place and columns its row of `item_tables` holds. It names no contractor, and a value of 0 is one with no value set yet (redix-api #197 R5, the release 1 baseline (00074)).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK FK | `item_tables.id` |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| value | INTEGER (money, in ten-thousandths) | not null |  |  |
| unit_price | INTEGER (money, in ten-thousandths) | not null |  |  |
| quantity | INTEGER (money, in ten-thousandths) | not null |  |  |
| notes | TEXT (at most 1000) | not null |  |  |
| is_active | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `project_id`.

### contract_attachments

The documents a contract carries (UC-020); a row stays once attached.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| contract_id | TEXT (UUID) | not null | PK FK | `contracts.id` |
| attachment_id | TEXT (UUID) | not null | PK FK | `attachments.id` |

Unique: the key only.

Other indexes: `attachment_id`.

### attachments

The pictures and PDFs each project keeps (FR-09): the record of each file in the attachment folder.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| storage_path | TEXT (at most 200) | not null |  |  |
| file_name | TEXT (at most 255) | not null |  |  |
| content_type | TEXT (at most 255) | not null |  |  |
| size_bytes | INTEGER | not null |  |  |
| sha256 | TEXT (at most 64) | not null |  |  |
| uploaded_by_user_id | TEXT (UUID) | not null | FK | `users.id` |
| uploaded_at | TEXT (a UTC moment) | not null |  |  |

Unique: the key only.

Other indexes: `project_id, sha256`; `uploaded_by_user_id`.

### documents

A project's documents: a file of the attachment store kept under a name, in an optional group (UC-064).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| attachment_id | TEXT (UUID) | not null | FK | `attachments.id` |
| name | TEXT (at most 200) | not null |  |  |
| group_name | TEXT (at most 100) | not null |  |  |
| uploaded_by_user_id | TEXT (UUID) | not null | FK | `users.id` |
| uploaded_at | TEXT (a UTC moment) | not null |  |  |

Unique: `project_id, attachment_id`.

Other indexes: `attachment_id`; `uploaded_by_user_id`.

## The ledger

Every entry, the table it is in, what it names, its approval steps and its files.

```mermaid
erDiagram
    projects ||--o{ entries : "project_id"
    users ||--o{ entries : "created_by_user_id"
    entries ||--o| entry_tables : "entry_id"
    item_tables ||--o{ entry_tables : "table_id"
    entries ||--o| entry_accounts : "entry_id"
    accounts ||--o{ entry_accounts : "account_id"
    entries ||--o| entry_payment_methods : "entry_id"
    payment_methods ||--o{ entry_payment_methods : "payment_method_id"
    entries ||--o| entry_suppliers : "entry_id"
    suppliers ||--o{ entry_suppliers : "supplier_id"
    entries ||--o{ entry_decisions : "entry_id"
    users ||--o{ entry_decisions : "user_id"
    attachments ||--o{ entry_attachments : "attachment_id"
    entries ||--o{ entry_attachments : "entry_id"
```

### entries

The ledger: every movement of money, of any kind; the table it is in is its row of `entry_tables`, and what the other columns its table ticks hold is in `column_values`, under each column's key.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| kind | INTEGER | not null | FK | `lk_entry_kind.id`: 0 Purchase, 1 ContractorPayment, 2 Revenue, 3 PartnersEquity, 4 Distribution |
| status | INTEGER | not null | FK | `lk_entry_status.id`: 0 Draft, 1 PendingApproval, 2 Approved, 3 Rejected, 4 Removed |
| entry_date | TEXT (a date) | not null |  |  |
| amount | INTEGER (money, in ten-thousandths) | not null |  | As counted: the amount typed, × −1 while the entry sets its table's minus column on (findings row 517), or «إضافة مبلغ» in «توزيعات الأرباح» (findings row 678); a payout is kept as typed, its kind taking it out (the owner, 27 Dec 2026, migration 00103) |
| description | TEXT (at most 2000) | not null |  |  |
| created_by_user_id | TEXT (UUID) | not null | FK | `users.id` |
| created_at | TEXT (a UTC moment) | not null |  |  |
| approved_at | TEXT (a UTC moment) | not null |  |  |
| column_values | TEXT (JSON) | not null |  |  |
| number | INTEGER | not null |  | «رقم القيد», its number in its project, never changed (redix-api #128) |
| movement | INTEGER | not null | FK | `lk_movement_type.id`: 0 None, 1 Plus, 2 Minus, as chosen (redix-api #211 D8) |

Unique: the key; `project_id, number`.

Other indexes: `project_id, created_at, number` (a page of entries in their order, #87); `project_id, status, created_at, number, kind, amount, id` (the entries of one status in their order, and what a balance sums, #87); `project_id, status, entry_date, number` (a project's approved entries by date, as the reports read them, and a period's, migration 00120). Those on `created_by_user_id`, `kind`, `movement` and `status` alone were dropped, since no query read them (migration 00124).

### entry_tables

The table each entry is in, the one owner every sum reads (redix-api #193 R23); and for a contract's, whether the payment is outside what it agreed.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| entry_id | TEXT (UUID) | not null | PK FK | `entries.id` |
| table_id | TEXT (UUID) | not null | FK | `item_tables.id` |
| is_outside_contract | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `table_id`.

### entry_accounts

The account an entry moves, a row only when it names one (redix-api #193 R8).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| entry_id | TEXT (UUID) | not null | PK FK | `entries.id` |
| account_id | TEXT (UUID) | not null | FK | `accounts.id` |

Unique: the key only.

Other indexes: `account_id`.

### entry_payment_methods

The method an entry was paid by, a row only when it names one.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| entry_id | TEXT (UUID) | not null | PK FK | `entries.id` |
| payment_method_id | TEXT (UUID) | not null | FK | `payment_methods.id` |

Unique: the key only.

Other indexes: `payment_method_id`.

### entry_suppliers

The supplier of an entry, a row only when it names one.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| entry_id | TEXT (UUID) | not null | PK FK | `entries.id` |
| supplier_id | TEXT (UUID) | not null | FK | `suppliers.id` |

Unique: the key only.

Other indexes: `supplier_id`.

### entry_decisions

Each entry's steps through approval: sent, approved, rejected.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | INTEGER | null | PK |  |
| entry_id | TEXT (UUID) | not null | FK | `entries.id` |
| action | INTEGER | not null | FK | `lk_entry_decision_action.id`: 0 Submit, 1 Approve, 2 Reject |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| at | TEXT (a UTC moment) | not null |  |  |
| reason | TEXT (at most 500) | not null |  |  |

Unique: the key only.

Other indexes: `entry_id`. Those on `action` and `user_id` were dropped, since no query read them (migration 00124).

### entry_attachments

The files each entry carries, and what each file is to it.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| entry_id | TEXT (UUID) | not null | PK FK | `entries.id` |
| attachment_id | TEXT (UUID) | not null | PK FK | `attachments.id` |
| role | INTEGER | not null | FK | `lk_entry_attachment_role.id`: 0 Invoice, 1 Receipt, 2 Other |

Unique: the key only.

Other indexes: `attachment_id`; `role`.

## Money: accounts, transfers and reconciliations

Where the money sits, how it moves between accounts, and the checks against the books.

```mermaid
erDiagram
    projects ||--o{ accounts : "project_id"
    accounts ||--o| account_custodians : "account_id"
    users ||--o{ account_custodians : "user_id"
    accounts ||--o{ transfers : "from_account_id"
    accounts ||--o{ transfers : "to_account_id"
    projects ||--o{ transfers : "project_id"
    users ||--o{ transfers : "created_by_user_id"
    projects ||--o{ reconciliations : "project_id"
    users ||--o{ reconciliations : "user_id"
    accounts ||--o{ reconciliation_balances : "account_id"
    reconciliations ||--o{ reconciliation_balances : "reconciliation_id"
```

### accounts

Where each project's money sits: a bank account or a cash custody (FR-22).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| type | INTEGER | not null | FK | `lk_account_type.id`: 0 Bank, 1 CashCustody |
| name | TEXT (at most 100) | not null |  |  |
| is_active | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `project_id`; `type`.

### account_custodians

Who holds which account; one row at most per account.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| account_id | TEXT (UUID) | not null | PK FK | `accounts.id` (cascade delete) |
| user_id | TEXT (UUID) | not null | FK | `users.id` |

Unique: the key only.

Other indexes: `user_id`.

### transfers

Money moved between two accounts of a project (FR-23): counted in both balances, never in the surplus.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| from_account_id | TEXT (UUID) | not null | FK | `accounts.id` |
| to_account_id | TEXT (UUID) | not null | FK | `accounts.id` |
| amount | INTEGER (money, in ten-thousandths) | not null |  | no foreign key: a `permission` name, held by the check `CK_Transfers_Amount` (until redix-api #120) |
| date | TEXT (a date) | not null |  |  |
| notes | TEXT (at most 1000) | not null |  |  |
| created_by_user_id | TEXT (UUID) | not null | FK | `users.id` |
| created_at | TEXT (a UTC moment) | not null |  |  |

Unique: the key only.

Other indexes: `from_account_id`; `project_id`; `to_account_id`. The one on `created_by_user_id` was dropped, since no query read it (migration 00124).

Check `CK_Transfers_Amount`: `([amount]>(0))`.

Check `CK_Transfers_TwoAccounts`: `([from_account_id]<>[to_account_id])`.

### reconciliations

Each check of the accounts against the books.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| at | TEXT (a UTC moment) | not null |  |  |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| actual_total | INTEGER (money, in ten-thousandths) | not null |  | The total the check counted, an account it left out at its books |
| difference | INTEGER (money, in ten-thousandths) | not null |  | That total less the surplus when the check was saved |

`actual_total` and `difference` are what the check counted and found when it was saved, which no entry approved after it moves (redix-api #227).

Unique: the key only.

Other indexes: `project_id, at`; `user_id`.

### reconciliation_balances

What one account really held at a reconciliation; named in the plural as every other table is since findings row 215.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| reconciliation_id | TEXT (UUID) | not null | PK FK | `reconciliations.id` (cascade delete) |
| account_id | TEXT (UUID) | not null | PK FK | `accounts.id` |
| actual_balance | INTEGER (money, in ten-thousandths) | not null |  |  |

Unique: the key only.

Other indexes: `account_id`.

## Reports, history and notifications

What was issued, what was done, and who was told.

```mermaid
erDiagram
    projects ||--o{ periodic_reports : "project_id"
    users ||--o{ periodic_reports : "issued_by_user_id"
    users ||--o{ history : "user_id"
    users ||--o{ notifications : "user_id"
    projects ||--o{ notifications : "project_id"
    notifications ||--o| notification_entries : "notification_id"
    notifications ||--o| notification_requests : "notification_id"
    entries ||--o{ notification_entries : "entry_id"
```

### periodic_reports

Each numbered periodic report as it was issued, with its snapshot (BR-26).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| number | INTEGER | not null |  |  |
| issued_at | TEXT (a UTC moment) | not null |  |  |
| issued_by_user_id | TEXT (UUID) | not null | FK | `users.id` |
| expenses_total | INTEGER (money, in ten-thousandths) | not null |  |  |
| snapshot | TEXT (JSON) | not null |  |  |

Unique: `project_id, number`.

Other indexes: `issued_by_user_id`.

### history

Who did what to which record, when, and in which project (FR-21); append-only: the triggers `history_is_append_only_update` and `history_is_append_only_delete` refuse any UPDATE or DELETE (AC-21.1).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | INTEGER | null | PK |  |
| at | TEXT (a UTC moment) | not null |  |  |
| project_id | TEXT (UUID) | not null |  | no foreign key: the project the record belongs to; empty for one outside any project, such as a user |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| action | TEXT (at most 30) | not null | FK | `lk_history_action.name` (by name) |
| table_name | TEXT (at most 128) | not null |  |  |
| record_id | TEXT (UUID) | not null |  | no foreign key: the id of the record in `table_name` it was done to |
| before | TEXT (JSON) | not null |  |  |
| after | TEXT (JSON) | not null |  |  |
| trace_id | TEXT | not null |  | The trace id of the request that wrote it (redix-api #150), the same on every line of one request (UC-069); `''` before 18 Nov 2026 |

Unique: the key only.

Other indexes: `action`; `project_id, id`; `table_name, record_id`, for «سجلي»; `project_id, trace_id, at, user_id, table_name, action`, what one request wrote, for the project history (UC-069 R2, migration 00119). The one on `user_id` was dropped, since no query read it (migration 00124).

Triggers `history_is_append_only_update` and `history_is_append_only_delete`: refuse any UPDATE or DELETE.

### notifications

What each person was told about an entry or a project (UC-036).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| user_id | TEXT (UUID) | not null | FK | `users.id` |
| project_id | TEXT (UUID) | not null | FK | `projects.id` |
| kind | INTEGER | not null | FK | `lk_notification_kind.id`, 0 to 15 |
| at | TEXT (a UTC moment) | not null |  |  |
| is_read | INTEGER (0 or 1) | not null |  |  |

Unique: the key only.

Other indexes: `project_id`; `user_id, at`; `user_id` of the unread notices alone (`WHERE is_read = 0`), through which the bell counts a person's unread notices and a person's unread notice of a kind is found, among their unread ones rather than every notice they were told (migration 00127). The one on `kind` was dropped, since no query read it but that one, through every notice of the kind (migration 00124).

### notification_entries

The entry each notification about one opens (findings row 214); a notification about the project itself has no row.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| notification_id | TEXT (UUID) | not null | PK FK | `notifications.id` (cascade delete) |
| entry_id | TEXT (UUID) | not null | FK | `entries.id` |

Unique: the key only.

Other indexes: `entry_id`.

### notification_requests

The request a notice waiting for a decision names, a permission request or a request to join, so deciding or withdrawing it reads the notice for everyone it was told to (UC-036, the owner, 28 Dec 2026). `request_id` has no foreign key, as `history.record_id` has none: the request is in `permission_requests` or `join_requests`, and a withdrawn one is deleted while its notices stay.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| notification_id | TEXT (UUID) | not null | PK FK | `notifications.id` (cascade delete) |
| request_id | TEXT (UUID) | not null | | `permission_requests.id` or `join_requests.id` |

Unique: the key only.

Other indexes: `request_id`.

## Words and configuration

The words the app shows and the values that may change while the API runs.

```mermaid
erDiagram
    translation_keys ||--o{ translations : "translation_key_id"
```

### translation_keys

Every word the app shows, by key.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| key | TEXT (at most 100) | not null |  |  |
| description | TEXT (at most 500) | not null |  |  |

Unique: `key`.

### translations

The value of one word in one language.

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| translation_key_id | TEXT (UUID) | not null | FK | `translation_keys.id` (cascade delete) |
| language | TEXT (at most 2) | not null |  |  |
| value | TEXT (at most 1000) | not null |  |  |

Unique: `translation_key_id, language`.

Other indexes: `language` (#87).

### config_values

The configurable values, such as how long the app waits for an answer (UC-070), and every setting an instance needs (redix-api #186).

| Column | Type | Null | Key | Points at |
| --- | --- | --- | --- | --- |
| id | TEXT (UUID) | not null | PK |  |
| key | TEXT (at most 100) | not null |  |  |
| value | TEXT (at most 4,096, since 00086: a Google service account's key, redix-api #53) | not null |  |  |
| is_public | INTEGER (0 or 1) | not null |  |  |

Unique: `key`.

`is_public` says which values the app may read: `GET /config` answers those alone, and a value not marked is never answered (redix-api #186 R3, R4).
