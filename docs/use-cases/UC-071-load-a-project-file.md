[Documentation](../README.md) › UC-071

# UC-071: Export a project's tables, and import a file

**What it is for:** moving a project's tables to another project, and bringing in a project that lived in Excel (FR-57, BR-43, redix-api #193 R13). Export hands over the project's tables as one JSON file. Import adds to a project everything in a file that it lacks, and changes or removes nothing it holds (R16). A file may also carry entries: their rows are recorded and approved through the same rules as Add entry, its actual balances are entered and its report is issued. One refusal, and nothing is saved.
**Who uses it:** whoever holds `ManageProjectFiles` («ملفات المشروع»), which every `ManageProject` holder was given by migration 00009 (D1; UC-073 D2), into an approved project not finished. A file that carries entries, contracts, balances or a report also needs what recording them by hand does - `RecordEntries`, `ChargeAnyAccount`, `ApproveEntries`, `MoveMoney` and `GenerateReports`, over every table (the owner, 24 Nov 2026, findings row 342) - and a project that holds no entry yet (D4, D10).
**Issue:** redix-api #132 "Load a project's JSON file into REDIX: its structure, entries, actual balances and last report", and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the file's first shape is redix-api #130's.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/project-file/json` | `ManageProjectFiles` | `200` the project's tables, `application/json`; `403` |
| `POST /projects/{projectId}/project-file?preview=true` with the file as a form's `file` | `ManageProjectFiles` | What the import would answer, with nothing saved |
| `POST /projects/{projectId}/project-file` with the file as a form's `file`, as every file the app sends, so its upload waits as long as a file may (UC-070) | `ManageProjectFiles` (D1) | `200` `{ adds: [{ part, count }], entries, tables, report }`: how many of each part it added, how many entries were recorded and approved, in how many tables, and the report issued, 0 for none; `400` `notAProjectFile` or `newerVersion`, nothing read (AC-57.9); `403` `needsWhatLoadingDoes` for a file that carries entries and a caller who may not record them; `409` `projectHasEntries` for such a file into a project holding an entry (AC-57.3); `400` `rowsRefused` with every refusal under `rows`, nothing saved (AC-57.5); `403` without `ManageProjectFiles` (AC-57.2); `409` `projectFinished` |

A part is `categories`, `items`, `tables`, `columnSets`, `columns`, `lists`, `choices`, `accounts`, `paymentMethods`, `suppliers` or `actualBalances`.

A refusal under `rows` says where it is, by the file's names: `category`, `item`, `table` - or a set's or a list's name - and `row`, the row's place in its table counted from 1, as the sheet's «#» counts it, 0 for the part itself; then `owner`, whose rule refused it, which says whose words the app shows (D14): `entry` for Add entry's codes (`expenses.*`), `structure` (`categories.*`), `column`, `list`, `account`, `contract`, `supplier`, `paymentMethod`, `reconciliation`, or `file` for the import's own, `accountNotInProject`, `attachmentNotInFile`, `unknownChoice`, `columnHoldsOther`, `unknownSet` and `reportAlreadyIssued` (`projects.loadFile.*`); then `code`, and the `value` and `column` a code names.

## How it imports

One change, `changes.Writer.Run`, holds everything in one transaction; a refusal anywhere returns before it commits, so nothing is saved (D3). A preview does the same and is undone at the end. The import holds no rule of its own: each part goes to the owner that takes it by hand.

| Part | Owner | When the project lacks it |
| --- | --- | --- |
| A list and its choices | `structure.AddList`, `structure.AddChoice` | Added (G6) |
| A column set and its columns | `structure.AddSet`, `structure.CreateColumn` | Added, a column at its set's end (G6); one of the same name holding something else is refused, `columnHoldsOther` (G7) |
| A main category, an item | `structure.AddCategory`, `structure.AddItem`; found by name on its side, an item within its category or among those standing alone | Added at the end (D5, D13) |
| A table | `contracts.CreateTable`, with its column set; one without a name is the item's own (redix-api #193 R30) | Added (D5) |
| A bank account | `accounts.Add` | Added; a cash custody belongs to a person of one project and is never added (D12) |
| A payment method | `settings.AddPaymentMethod`, paying from the accounts it names that the project has (D13) | Added |
| A supplier | `suppliers.Add`, with the item it is usually paid for | Added |
| A contract's payments | `contracts.CreateTable`; its contractor is the table's name, a supplier added when missing, its value `contractAmount`, an open value when empty | Added (D6) |
| A row | `entries.Record`, telling no decider, then `entries.Approve` in the caller's name; it counts as approved from the file's report time, while its History lines keep the moment of the import (D7, D12). The rows are recorded by their date, then in the file's order, so each takes its «رقم القيد» in the calendar's order (redix-api #128 D6) | - |
| The actual balances | `accounts.Enter`: one reconciliation, a difference staying visible (D8) | An account the project lacks is `accountNotInProject` (D6); a balance that is not an amount is `invalidAmount` under the reconciliation's words, naming its account (#125) |
| The report | `reports.Issue` with the file's number and time; none for a file with none (D9) | A number the project issued already is `reportAlreadyIssued`, found before anything is saved |

## The file

Every part names another by its name, so a file fits any project. What is worked out is not in it.

```
{ format: "redix.project", version: 4, project: "<name>",
  report?: { number, date: "yyyy-MM-dd", time: "HH:mm" },
  lists: [ { name, choices: [ { name, isDisabled? } ] } ],
  columnSets: [ { name, columns: [ { name, holds, list?, isRequired, showInReports } ] } ],
  categories: [ { name, isRevenue, isDisabled?, items: [ { name, side, showsTablePercentages?, isDisabled?,
      tables: [ { name, kind?, columnSet, contractAmount?, rows?: [ { <column name>: value } ] } ] } ] } ],
  accounts: [ { name, type?, isDisabled?, actualBalance? } ],
  paymentMethods: [ { name, isDisabled?, paysFrom: [ <account name> ] } ],
  suppliers: [ { name, vatNumber?, mobile?, isDisabled? } ] }
```

| Part | How it is read |
| --- | --- |
| `categories` | A main category with its items; with no name, an item standing alone (R19) |
| `columnSets` | Every set has its date, its movement type, its account and its amount (redix-api #193 R47, R60) |
| `rows` | A value under each column's name; of a list, its choice's name; of «نوع الحركة», «إضافة مبلغ» or «سحب مبلغ», and the amount above zero (redix-api #193 R47, R48) |
| `report` | Its number, and its date and time in the project's zone; a file with none, or numbered 0, issues no report (D9) |
| `project` | Not read: the project is the one the manager chose (G1) |

An export writes the project's lists, sets, lines, tables, bank accounts, payment methods and approved suppliers, the disabled ones too, each saying so. It writes no entry, contract, person, custody or balance. A file of version 1, 2 or 3 is not read (D14, redix-api #193 R23, R49).

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| redix-api #128 D6: a loaded file's rows are numbered by their date, then the file's order, not the order of its tables | `projectfile.Import` | `LoadAProjectFileTest.aLoadedFilesRowsAreNumberedByTheirDateThenTheFilesOrderNotTheOrderOfItsTables` |
| AC-57.9: a file that is not a REDIX project file, is not laid out as one, or is of version 1, is refused with `notAProjectFile`, and nothing is read; one of a newer version with `newerVersion`, before its shape is read (redix-api #193 D14) | `projectfile.read` | `LoadAProjectFileTest.aFileThatIsNotARedixProjectFileOrIsOfAnOlderVersionIsRefusedAndNothingIsRead`, `LoadAProjectFileTest.aFileOfANewerVersionIsRefusedBeforeItsShapeIsRead`, `LoadAProjectFileTest.withoutManageProjectFilesTheRouteAnswers403AndNothingIsSaved`, `LoadAProjectFileTest.aFileThatCarriesEntriesIsRefusedIntoAProjectHoldingOne` |
| R13, R16: a project's exported tables, imported into another, are the same there, and add nothing the second time | `projectfile.Export`, `projectfile.Import` | `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| R16: an import only adds to what the project holds: nothing is renamed, changed or removed | `projectfile.Import` | `LoadAProjectFileTest.aPreviewSaysWhatTheImportWouldAddAndSavesNothing`, `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| D10: a file of tables alone needs `ManageProjectFiles` alone, and comes into a project that holds entries | `projectfile.refuseRecording` | `LoadAProjectFileTest.aFileOfTablesAloneNeedsTheFilesPermissionAloneAndComesIntoAProjectHoldingEntries` |
| D7, BR-43: an entry recorded for a project file passes every check of Add entry and keeps its decision, and tells no decider, while Add entry tells them | `entries.Recorder.Record` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved`, `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheManagersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| D9, AC-57.7: a report is issued with the number and the time it is given, and the next one follows it | `reports.Issue` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| AC-57.1, R13, D5, D6, D7, D13: a file brings its missing lists, sets, categories, items, tables, accounts, contracts, suppliers and payment methods, and every row is recorded and approved in the manager's name, telling no decider | `projectfile.Import` | `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheManagersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| AC-57.6: after the load the summary, its revenue, its expenses and its surplus equal the file's | `projectfile.Import` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| AC-57.7, AC-57.8, D9: the file's report is issued with its number and time, the next follows it, and its actual balances are the latest reconciliation | `projectfile.Import`, `reports.Issue`, `accounts.Enter` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| D12: no imported entry shows as new, while one approved after the import does | `entries.Approve` | `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheManagersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| AC-57.2: without `ManageProjectFiles` the route answers 403 and nothing is saved | `projectfile.Map` | `LoadAProjectFileTest.aFileThatIsNotARedixProjectFileOrIsOfAnOlderVersionIsRefusedAndNothingIsRead`, `LoadAProjectFileTest.aFileOfANewerVersionIsRefusedBeforeItsShapeIsRead`, `LoadAProjectFileTest.withoutManageProjectFilesTheRouteAnswers403AndNothingIsSaved`, `LoadAProjectFileTest.aFileThatCarriesEntriesIsRefusedIntoAProjectHoldingOne`, `archive.ArchiveAndRetrieveAProjectTest.withoutManageProjectFilesNeitherTheArchiveNorTheRetrieveAnswers |
| Findings row 342: a file that carries entries records them paid from the project's accounts, approves them, records the real balances and issues the report in the caller's name, so it also needs `RecordEntries`, `ChargeAnyAccount`, `ApproveEntries`, `MoveMoney`, `GenerateReports` and every table; without them it is refused `needsWhatLoadingDoes`, and nothing is saved. Row 428, Load file gray without them: retired, importing is open to whoever holds `ManageProjectFiles` (redix-api #193 D10) | `access.Access.LoadsProjectFiles`, `projectfile.refuseRecording` | `projectfile.LoadAProjectFileTest.loadingAProjectFileNeedsWhatTheFileDoesInTheirNameBesideManagingProjectFiles, `web. |
| AC-57.3: a file that carries entries into a project holding one is refused with `projectHasEntries`. D15, `holdsEntries` on a project: retired (redix-api #193 D10) | `projectfile.refuseRecording` | `LoadAProjectFileTest.aFileThatIsNotARedixProjectFileOrIsOfAnOlderVersionIsRefusedAndNothingIsRead`, `LoadAProjectFileTest.aFileOfANewerVersionIsRefusedBeforeItsShapeIsRead`, `LoadAProjectFileTest.withoutManageProjectFilesTheRouteAnswers403AndNothingIsSaved`, `LoadAProjectFileTest.aFileThatCarriesEntriesIsRefusedIntoAProjectHoldingOne` |
| AC-57.4, AC-57.5, R16, G3: a row Add entry refuses keeps its code, every refusal is listed with its place, a file named in a row is `attachmentNotInFile`, and nothing is saved | `projectfile.Import`, `entries.Recorder.Record` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| G4, G7: a choice the column's list does not have is `unknownChoice`, naming the value and the column; a column of the file that holds something else in the project is `columnHoldsOther` | `projectfile.Import` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| D14: a part its owner refuses is listed with that owner's code, and nothing is saved | `projectfile.Import` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| AC-57.8, D6: an account of the actual balances the project lacks is `accountNotInProject`, and nothing is saved | `projectfile.Import` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| #125: an actual balance that is not an amount is `invalidAmount`, owned by the reconciliation and naming its account, where it was read as 0; nothing is saved | `projectfile.Import` | `LoadAProjectFileTest.anActualBalanceThatIsNotAnAmountIsRefusedNamingItsAccountAndNothingIsSaved` |
| AC-29.3: a file whose report the project already issued is `reportAlreadyIssued`, listed before anything is saved; one whose number it has not issued loads beside the reports before it | `projectfile.Import` | `LoadAProjectFileTest.aFileWhoseReportNumberTheProjectHasNotIssuedLoadsBesideTheReportsBeforeIt`, `LoadAProjectFileTest.aFileWhoseReportTheProjectAlreadyIssuedIsRefusedBeforeAnythingIsSaved` |

## On the web: Export tables and Import a file (redix-api #175 D3, #193 R13)

Both are the app's card buttons as items of the side menu, for whoever holds ManageProjectFiles. Export tables hands the file over at once, named as the app names it. Import a file opens its tab: what importing does, and the file to choose, gray with its reason in a finished project. Choosing one asks the rule what it would add, and the tab shows it as the app's question does, with Import, which sends the same file again and says what it brought. Refused, it says why in the app's words, and a file refused over its rows lists every one of them - where it is, and why in the words of the rule that refused it - as the app's Refused screen lists them. Its pages are in `go-backend/web` (`projectfiles.go`, `projectfiles.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /project-file/tables` | Export tables | `200` the file; `404` without ManageProjectFiles |
| `GET /tab/loadFile` | Import a file | `200` the tab's content |
| `POST /load-file/preview`, `POST /load-file/import` | What the form's `file` would add, or the import itself | `200` the question, or what it brought, or why not with every refusal; `403` without ManageProjectFiles; `404` with no project open |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Import a file asks what it would add, then adds it, and lists every refusal with its place and its owner's words, nothing saved; its file is gray in a finished project, and whoever lacks ManageProjectFiles sees neither button (AC-57.5, AC-58.8, redix-api #193 R13) | `projectfile.Import`, `web.site.loadFile` | `redixweb.ProjectFilesTest.importAFileListsEveryRowItWasRefusedForAndSaysWhenThereIsNothingToAdd`, `redixweb.ProjectFilesTest.aFileIsImportedOnceItsPreviewIsConfirmedAndAddsNothingTheSecondTime` |
