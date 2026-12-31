[Documentation](../README.md) › UC-069

# UC-069: Read the history

**What it is for:** knowing who did what in a project, and when (FR-21), and each person knowing what was done to their own login.
**Who uses it:** «سجل المشروع» whoever holds `SeeProjectHistory` («يرى سجل المشروع»), which whoever registers or starts a project holds; «سجلي» everyone signed in.
**Issue:** redix-api #86; the app's screens are «سجل المشروع» in Project settings and «سجلي» in Shared settings. Writing the history is UC-005.

## Endpoints

| Route | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{id}/history?area=&by=&before=&text=` | `SeeProjectHistory` | A page of the project's actions, newest first, the caller's number of rows at a time (redix-api #235 R9) |
| `GET /me/history?area=&by=&before=&text=` | Any session | A page of the caller's own login's lines |

`area` keeps one kind (any other text, every kind), `by` one person's lines, `before` the lines older than the one named, `text` those holding what was typed. The accounts' and approvals' histories take the same `by`, `before` and `text`.

A line of the project history is what was done (`action`), to what (`thing`), the record's `name`, what else it names (`about`), its old name after a rename (`nameWas`), the accounts money went `from` and `to` or the items a moved table went from and to, and its `amount` (0 for none). A changed project location is a `thing` of its own, `projectLocation` «موقع المشروع» (findings row 523). A line of «سجلي» is what happened to the login (`kind`), and the name, mobile and email a change of it gave (`about`).

## One request is one line

A request often writes several History lines: an expense its entry, its details and its file; an item its tables. Each line keeps the request's trace id (UC-005), and the project history shows a request once, through the line of the record it acted on:

| Record (History's table) | Thing | Kind (`area`) | Shown through, when the same request wrote it | Seen by |
| --- | --- | --- | --- | --- |
| Entries | `entry` القيد | `entries` | - | Whoever the entries screens show the entry to: never someone else's draft, an entry only of a table one sees (BR-31); one deleted since, whoever recorded it |
| EntryTables, EntryAccounts, EntryPaymentMethods, EntrySuppliers | `entry` | `entries` | Entries | As its entry |
| Invoices | `invoice` الفاتورة | `entries` | Entries | As its entry |
| EntryAttachments | `file` الملف | `entries` | Entries | As its entry |
| Attachments | `file` | `entries` | Always: a file shows through what it is attached to | - |
| Accounts, Transfers, Reconciliations, PaymentMethods | `account`, `transfer`, `reconciliation`, `paymentMethod` | `accounts` | - | Everyone holding the permission |
| AccountCustodians | `custody` العهدة | `accounts` | Accounts | Everyone holding the permission |
| Suppliers, Contracts | `supplier`, `contract` | `suppliers` | - | Everyone holding the permission |
| SupplierDefaultItems, old lines only: the usual item went on 5 Dec 2026 (findings row 446) | `supplier`, always `changed` | `suppliers` | Suppliers | Everyone holding the permission |
| ContractAttachments | `contractDocument` | `suppliers` | Contracts | Everyone holding the permission |
| Categories | `category` | `structure` | Projects | Everyone holding the permission |
| Items | `item` | `structure` | Projects | Everyone holding the permission |
| ItemTables | `table` الجدول | `structure` | Items | Whoever sees the table (BR-31) |
| ProjectColumns, ColumnChoices | `column`, `columnChoice` خيار العمود | `structure` | Projects, ProjectColumns | Everyone holding the permission |
| Projects, Units, ProjectTimeZones, Documents | `project`, `unit`, `timeZone`, `document` | `project` | - | Everyone holding the permission |
| PeriodicReports | `periodicReport`, created as `issued` | `project` | - | `SeeReports` |
| ProjectPermissions | `permission` الصلاحية | `people` | Projects | `SeeUsers` |
| InactiveMembers, ProjectRoleNames, UntickedTables, and ChosenPartners' lines from before 24 Nov 2026 | `person`, `roleName`, `tableSight` | `people` | ProjectPermissions | `SeeUsers` |
| Users | - | - | Never in a project's history: «سجلي» reads them | The person whose login it is |

The lines of Partners, removed on 3 Dec 2026, and of the column sets and lists with their columns and choices, which the project's columns replaced on 6 Dec 2026, were deleted on 27 Dec 2026 with the three words only they used, so Project History no longer reads them (migration 00097, findings row 609).

An entry's Create is said as `drafted`; every other action as `actionOf` says it: `created`, `changed`, `deleted`, `disabled`, `enabled`, `sent`, `approved` (an entry's, a project's, and an old reversal's), `rejected`, `restored`, `registered`, `closed`, `attached`, `given`, `taken`, and a project's `archived` and `retrieved`, the archive's moment under `about` (UC-073).

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R1 «سجل المشروع» needs `SeeProjectHistory`; whoever registers or starts a project holds it | `gate.Needs`, `users.TickStarter` | `ReadTheHistoryTest.theProjectHistoryOpensByItsPermissionWhichAProjectsStarterHolds` |
| R2 One request is one line: a part whose owner wrote in the same request shows through it; a file never alone; every table is a thing or says why it shows nowhere. A request a page begins or ends inside is read as the tables it wrote, not its lines, so a project file's load of thousands is one read (redix-api #232 point 7) | `histories.shown`, `histories.shownOf`, `histories.things` | `ReadTheHistoryTest.oneRequestIsOneLineOfTheRecordItActedOn`, `ReadTheHistoryTest.aProjectFilesLoadLongerThanAPageIsOneLineForEachEntryItSentAndEachItApprovedAcrossThePages`, `ReadTheHistoryTest.aChoiceAddedToAListColumnIsALineOfItsOwnAColumnsChoice`, `redixweb.HistoryTest.aChoiceAddedToAListColumnOnItsOwnIsALineOfItsOwn` (findings row 465) |
| R3 A line shows only to whoever may see its record | `things[...].seen` | `ReadTheHistoryTest.aLineShowsOnlyToWhoeverMaySeeItsRecord` |
| R4 A line names its record from History's own values, so a deleted record keeps its name | `histories.knowledge.ownValues` | `ReadTheHistoryTest.aLineNamesItsRecordEvenAfterItIsDeleted` |
| R5 Newest first, the caller's number of rows at a time (redix-api #235 R9), filtered by kind and person, searched by its words | `histories.page` | `ReadTheHistoryTest.aHistoryIsFilteredByKindAndPersonAndSearched`, `PagedListsTest.eachHistoryAnswersAPageOfTheCallersNumberOfRows` |
| R6 «سجلي» reads the lines of the caller's own login alone, never a hash, a code or a token | `histories.myHistory`, the query `HistoryOfLogin` | `ReadTheHistoryTest.myHistoryIsMyOwnLoginsLinesAlone` |
| R7 Every line keeps the trace id of the request that wrote it; a new permission takes no older one's number | `history.Write`, `access.All` | `ReadTheHistoryTest.everyRequestIsItsOwnLineAndAnswersItsTraceId` |
| Findings row 523 (the owner, 12 Dec 2026): a table moved to another item says the item it left and the item it went to, «من … إلى …»; a changed project location is a line of its own kind, «موقع المشروع», since a map link reads as no text (redix-api #194 R8, #200 R8) | `histories.projectLineOf`, `histories.knownAbout` | `ReadTheHistoryTest.aMovedTablesLineNamesTheItemItLeftAndTheItemItWentToAndARenamedOneNamesNone`, `ReadTheHistoryTest.aChangedLocationIsALineOfItsOwnKindAndAChangedDescriptionStaysAChangeOfTheProject`, `ManageProjectsAndUnitsTest.moreInfoALocationIsKeptForEveryoneInTheProjectAndInTheHistory` |
| R8 A line only when something changed: a save that changes nothing - an account disabled again, an entry's description or a contract saved as it was, an entry sent back through Edit as it is with its table, account, payment method, supplier and file - writes no line (findings rows 493 and 528, 9 and 13 Dec 2026) | `changes.SaveAs`, `entries.rowsHeld` | `ReadTheHistoryTest.aSaveThatChangesNothingWritesNoLine`, `ReadTheHistoryTest.anEntrysDescriptionSavedAgainAsItIsWritesNoLine`, `ReadTheHistoryTest.anEntrySavedAgainThroughEditAsItIsWritesNoLine`, `ReadTheHistoryTest.anEntryWhoseAccountAloneIsChangedThroughEditWritesItsLine` |

## On the web: the project history and My history (redix-api #172)

«سجل المشروع» opens from the side menu for whoever holds SeeProjectHistory, as the app's screen: every action in the project, one line per request, newest first, each only for someone who may see its record, from `histories.ProjectHistoryOf`, the function `GET /projects/{id}/history` calls too. Each line says what was done to what - a permission by its own word -, what it was about, the name it had, what it went from and to, and its amount, then who did it and when in the project's time; a search, the kind (the app's areas in a project) and the person narrow it, and Show more adds the next page. «سجلي» opens from the top bar beside the person's name, for everyone signed in (#172 D1), from `histories.MyHistoryOf`, the function `GET /me/history` calls too: every line of the person's own login, whoever wrote it, narrowed by a search and the kind (signing in, biometrics, their details). Both are drawn on `web/histories/history.go`'s one owner of a history page, with the other three.

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/projectHistory?text=&area=&by=` | «سجل المشروع», in its tab | `200` the tab's content; the item stays out of the menu without SeeProjectHistory |
| `GET /project-history?before=&text=&area=&by=` | Its next page, asked by the mark under it as it scrolls into view (redix-api #235 R5) | `200` its lines, with the mark again while there is more; `404` without SeeProjectHistory |
| `GET /tab/myHistory?text=&area=` | «سجلي», in its tab | `200` the tab's content, a project chosen or not |
| `GET /my-history?before=&text=&area=` | Its next page | `200` its lines |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The project history says each line as the app's does, narrowed by kind, person and search; only whoever holds SeeProjectHistory reads it; a failing database answers 500 (UC-069 R1-R5) | `histories.ProjectHistoryOf`, `web/histories.projectLineText` | `redixweb.HistoryTest.theProjectHistoryListsTheEntriesApprovedAndNarrowsToAKind` |
| My history tells every line of the person's own login, opened from the top bar with or without a project; a failing database answers 500 (UC-069 R6) | `histories.MyHistoryOf`, `web/histories.site.myHistoryOf` | `redixweb.HistoryTest.myHistoryFromTheTopBarListsMySigningIn` |
| My history narrows to signing in, the fingerprint and the details, and offers no password kind, since no password exists (redix-api #190 R3) | `web/histories.loginAreas` | `redixweb.HistoryTest.myHistoryNarrowsToSigningInTheFingerprintAndTheDetailsAndOffersNoPasswordKind` |
