[Documentation](../README.md) › UC-071

# UC-071: Load a project file

**What it is for:** bringing a project that lived in Excel into REDIX in one step (FR-57, BR-43): its manager picks the project's JSON file, and REDIX adds the tables it names, records and approves every row through the same rules as Add entry, enters the actual balances and issues the file's report. One refused row, and nothing is saved.
**Who uses it:** whoever holds `ManageProjectFiles` («ملفات المشروع»), which every `ManageProject` holder was given by migration 00009 (D1; UC-073 D2), and what loading does in their name - `ApproveEntries`, `MoveMoney` and `GenerateReports`, over every table (the owner, 24 Nov 2026, findings row 342) - into an approved project that holds no entry yet (D4).
**Issue:** redix-api #132 "Load a project's JSON file into REDIX: its structure, entries, actual balances and last report"; the file's shape is redix-api #130's.

## Endpoint

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /projects/{projectId}/project-file` with the file as a form's `file`, as every file the app sends, so its upload waits as long as a file may (UC-070) | `ManageProjectFiles` (D1) | `200` `{ entries, tables, report }`: how many entries were recorded and approved, in how many tables, and the report issued, 0 for none; `400` `notAProjectFile` or `newerVersion`, nothing read (AC-57.9, `ProjectFileTests.AC_53_9_TheRouteRefusesAFileThatIsNotAProjectFileOrIsNewerAndNothingChanges`); `409` `projectHasEntries` (AC-57.3, `ProjectFileTests.AC_53_3_D15_AProjectHoldingAnEntrySaysSoAndRefusesTheFileWithProjectHasEntries`); `400` `rowsRefused` with every refusal under `rows`, nothing saved (AC-57.5, `ProjectFileTests.AC_53_4_AC_53_5_G3_ARowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`); `403` without `ManageProjectFiles` (AC-57.2, `ProjectFileTests.AC_53_2_WithoutManageProjectTheRouteAnswers403AndNothingIsSaved`); `409` `projectFinished` |

A refusal under `rows` says where it is, by the file's names: `category`, `item`, `table`, and `row`, the row's place in its table counted from 1, as the sheet's «#» counts it, 0 for the part itself; then `owner`, whose rule refused it, which says whose words the app shows (D14): `entry` for Add entry's codes (`expenses.*`), `structure` for a category, an item or a subgroup (`categories.*`), `contract`, `partner`, `supplier`, `paymentMethod`, `reconciliation`, or `file` for the load's own, `accountNotInProject`, `attachmentNotInFile`, `unknownChoice` and `reportAlreadyIssued` (`projects.loadFile.*`); then `code`, and the `columnKey`, `value` and `column` a code names. `GET /projects` says of each project `holdsEntries`, from the same query the route refuses with, so the app grays its button (D15).

## How it loads

One write, `changes.Writer.Write`, holds everything in one transaction; a refusal anywhere returns before it commits, so nothing is saved (D3). The load holds no rule of its own: each part goes to the owner that takes it by hand.

| Part | Owner | When the project lacks it |
| --- | --- | --- |
| A supplier, a payment method of the file's lists | `suppliers.Add` (approved, since the manager keeps the settings), `settings.AddPaymentMethod` | Added (D6) |
| A category, an item | `structure.AddCategory`, `structure.AddItem`; found by name, an item within its category | Added at the end (D5, D13) |
| A purchase or revenue table | `structure.AddSubgroup`; the item's own name is its general table | Added (D5) |
| A contract's payments | `contracts.Add`; its contractor is the table's name after «دفعات », a supplier added when missing, its value `contractAmount`, an open value when empty | Added (D6) |
| A partner | `partners.Add`, with no login | Added (D6) |
| An account | Found by name; the file carries no type or custodian | Refused, `accountNotInProject` (D6) |
| A row | `entries.Record`, telling no decider, then `entries.Approve` in the caller's name; it counts as approved from the file's report time, while its History lines keep the moment of the load (D7, D12). The rows are recorded by their date, then in the file's order, so each takes its «رقم القيد» in the calendar's order (redix-api #128 D6) | — |
| The actual balances | `accounts.Enter`: one reconciliation, a difference staying visible (D8) | A balance that is not an amount: refused, `invalidAmount` under the reconciliation's words, naming its account (#125) |
| The report | `reports.Issue` with the file's number and time; none for a file with none (D9) | A number the project issued already is `reportAlreadyIssued`, found before anything is saved |

Structure is added, never renamed or removed (D5). A table the caller is not offered is listed once, as `unknownTable`; its rows are not read.

## The file

REDIX's own model, as the generated workbook lays it out (redix-api #130), with what D11 adds: `accounts[].actualBalance`, and «الحساب» on the VAT refund table.

```
{ format: "redix.project", version: 1, project: "<name>",
  report: { number, date: "yyyy-MM-dd", time: "HH:mm" },
  accounts: [ { name, actualBalance } ],
  lists: [ { key, name, options: [ { id: "<key>-<n>", label, sign: "+" | "-" | "" } ] } ],
  categories: [ { name, items: [ { name, type, tables: [
      { name, kind, columns: [ { key, name, type, list? } ], rows: [ { <column key>: value } ], contractAmount?, details? } ] } ] } ] }
```

| Part | How it is read |
| --- | --- |
| `report` | Its number, and its date and time in Saudi Arabia's time; a file with none, or numbered 0, issues no report (D9) |
| `accounts` | Each account by its name, which the project must already hold (D6), with what it really held at the report (D8, D11) |
| `lists` | Every list once; a row keeps an option's id, and the option's label is the name REDIX knows it by |
| `categories` → `items` → `tables` | An item's `type` and a table's `kind` are named as `ItemType` is; a column's `type` as `ColumnDataType` is |
| `details`, `project` | Not read: the land details belong to redix-api #122 (D10), and the project is the one the manager chose (G1) |

## Rules and where they live

Each test named without `Test` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/<Class>.<name>`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| redix-api #128 D6: a loaded file's rows are numbered by their date, then the file's order, not the order of its tables | `projectfile.record` | `ProjectFileTests.R128_D6_ALoadedFilesRowsAreNumberedByTheirDateThenTheFilesOrderNotTheOrderOfItsTables` |
| AC-57.9: a file that is not a REDIX project file, or is not laid out as one, is refused with `notAProjectFile`, and nothing is read | `projectfile.read` | `ProjectFileTests.AC_53_9_AFileThatIsNotARedixProjectFileIsRefusedAndNothingIsRead`, `ProjectFileTests.AC_53_9_TheRouteRefusesAFileThatIsNotAProjectFileOrIsNewerAndNothingChanges` |
| AC-57.9: a file of a newer version is refused with `newerVersion` before its shape is read | `projectfile.read` | `ProjectFileTests.AC_53_9_AFileOfANewerVersionIsRefusedBeforeItsShapeIsRead`, `ProjectFileTests.AC_53_9_TheRouteRefusesAFileThatIsNotAProjectFileOrIsNewerAndNothingChanges` |
| A project file is read with its report, its actual balances, its lists and its tables | `projectfile.read` | `ProjectFileTests.AC_53_9_AProjectFileIsReadWithItsReportItsActualBalancesItsListsAndItsTables` |
| D2, D9: a file with no report, no accounts and no rows is its structure alone | `projectfile.read` | `ProjectFileTests.D9_D2_AFileWithNoReportNoAccountsAndNoRowsIsReadAsItsStructureAlone` |
| D7, BR-43: an entry recorded for a project file passes every check of Add entry and keeps its decision, and tells no decider, while Add entry tells them | `entries.Routes.record`, `AddAsync` | `ProjectFileTests.D7_AnEntryRecordedForAProjectFilePassesTheChecksOfAddEntry`, `D7_AnEntryRecordedForAProjectFileTellsNoDeciderWhileAddEntryTellsThem` |
| D9, AC-57.7: a report is issued with the number and the time it is given, and the next one follows it | `reports.Issue` | `ProjectFileTests.D9_AReportIsIssuedWithTheNumberAndTheTimeItIsGivenAndTheNextOneFollowsIt` |
| AC-57.1, D5, D6, D7, D13: a file loads its missing categories, items, tables, contracts, partners, suppliers and payment methods, and every row is recorded and approved in the manager's name, telling no decider | `projectfile.Routes.load` | `ProjectFileTests.AC_53_1_D5_D6_D7_D13_AFileLoadsItsMissingStructureAndEveryRowApprovedInTheManagersNameTellingNoDecider` |
| AC-57.6: after the load the summary, its revenue, its expenses and its surplus equal the file's | `projectfile.Routes.load` | `ProjectFileTests.AC_53_6_AfterTheLoadTheSummaryItsRevenueItsExpensesAndItsSurplusEqualTheFiles` |
| AC-57.7, AC-57.8, D9: the file's report is issued with its number and time, the next follows it, and its actual balances are the latest reconciliation | `projectfile.Routes.load`, `reports.Issue`, `accounts.Enter` | `ProjectFileTests.AC_53_7_AC_53_8_D9_TheFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| D2, D9: a file with no report, no accounts and no rows loads its structure alone and issues nothing | `projectfile.Routes.load` | `ProjectFileTests.D9_D2_AFileWithNoReportNoAccountsAndNoRowsLoadsItsStructureAloneAndIssuesNothing` |
| D12, G7: no loaded entry shows as new, while one approved after the load does | `entries.Routes.approve` | `ProjectFileTests.D12_G7_NoLoadedEntryShowsAsNewWhileOneApprovedAfterTheLoadDoes` |
| AC-57.2: without `ManageProjectFiles` the route answers 403 and nothing is saved | `projectfile.Map` | `ProjectFileTests.AC_53_2_WithoutManageProjectTheRouteAnswers403AndNothingIsSaved`, `archive.TestAC58_8_WithoutManageProjectFilesNoRouteOfTheProjectsFilesAnswers` |
| Findings rows 342 and 428: loading records the rows as entries paid from the project's accounts, approves them, records the real balances and issues the report in the loader's name, so it also needs `RecordEntries`, `ChargeAnyAccount`, `ApproveEntries`, `MoveMoney`, `GenerateReports` and every table; without them the route answers 403 and nothing is saved, and Load file stands gray saying so on the web and in the app | `access.Access.LoadsProjectFiles`, `projectfile.Routes.load`, `web.page.loadFileGray`, the app's `Project.mayLoadFile` | `projectfile.TestR342_LoadingNeedsEveryTableAndThePermissionsOfWhatItDoes`, `web.TestWeb_R342_LoadFileIsGrayForWhoeverMayNotDoWhatLoadingDoes` |
| AC-57.3, D15: a project holding an entry says so, and refuses the file with `projectHasEntries` | `projectfile.Routes.load`, `projects.sight.view` | `ProjectFileTests.AC_53_3_D15_AProjectHoldingAnEntrySaysSoAndRefusesTheFileWithProjectHasEntries` |
| AC-57.4, AC-57.5, G3: a row Add entry refuses keeps its code, every refused row is listed with its table and place, a file named in a row is `attachmentNotInFile`, and nothing is saved | `projectfile.Routes.load`, `entries.Routes.record` | `ProjectFileTests.AC_53_4_AC_53_5_G3_ARowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved` |
| G4: an option the file's lists do not hold, or a choice the table's list does not have, is `unknownChoice`, naming the value and the column | `projectfile.Routes.load` | `ProjectFileTests.G4_AnOptionTheFilesListsDoNotHoldOrAChoiceTheTablesListDoesNotHaveIsAnUnknownChoiceNamingItsColumn` |
| D14: a part its owner refuses is listed with that owner's code, and nothing is saved | `projectfile.Routes.load`, `structure.Routes.addItem` | `ProjectFileTests.D14_APartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| AC-57.8, D6: an account of the actual balances the project lacks is `accountNotInProject`, and nothing is saved | `projectfile.Routes.load` | `ProjectFileTests.AC_53_8_D6_AnAccountOfTheActualBalancesTheProjectLacksIsRefusedAndNothingIsSaved` |
| #125: an actual balance that is not an amount is `invalidAmount`, owned by the reconciliation and naming its account, where it was read as 0; nothing is saved | `projectfile.Routes.load` | `TestAnActualBalanceThatIsNotAnAmountIsRefusedNamingItsAccountAndNothingIsSaved` |
| AC-57.9: the route refuses a file that is not a project file, or is newer, and nothing changes | `projectfile.read`, `projectfile.Routes.load` | `ProjectFileTests.AC_53_9_TheRouteRefusesAFileThatIsNotAProjectFileOrIsNewerAndNothingChanges` |
| AC-29.3: a file whose report the project already issued is `reportAlreadyIssued`, listed before anything is saved; one whose number it has not issued loads beside the reports before it | `projectfile.Routes.load` | `ProjectFileTests.AC_29_3_AFileWhoseReportTheProjectAlreadyIssuedIsRefusedBeforeAnythingIsSaved`, `AC_29_3_AFileWhoseReportNumberTheProjectHasNotIssuedLoadsBesideTheReportsBeforeIt` |

## On the web: Load file (redix-api #175 D3)

Load file is the app's card button as an item of the side menu, for whoever holds ManageProjectFiles, opening its tab: what loading does, in the words of the app's question, the project file to choose, and Load, gray with its reason in a finished project or one holding entries, as the app grays its button. Load sends the file through `projectfile.Load`, the rule `POST /projects/{id}/project-file` runs, and the tab says what it loaded, as the app's bar does, or why not in the app's words; a file refused over its rows lists every one of them - its item, its table and its row, and why in the words of the rule that refused it - as the app's Refused screen lists them. Its pages are in `go-backend/web` (`projectfiles.go`, `projectfiles.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/loadFile` | Load file | `200` the tab's content |
| `POST /load-file` | Loads the form's `file` | `200` Load file saying what it loaded, or why not with every refused row; `403` without ManageProjectFiles; `404` with no project open |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Load file loads a project file into a project holding no entry, and lists every refused row with its place and its owner's words, nothing saved; it stands gray in a finished project or one holding entries, and whoever lacks ManageProjectFiles sees no Load file (AC-57.3, AC-57.5, AC-58.8) | `projectfile.Load` | `TestWeb_R175_UC071_LoadFileLoadsAProjectFileAndListsEveryRefusedRowAsTheApp` |
