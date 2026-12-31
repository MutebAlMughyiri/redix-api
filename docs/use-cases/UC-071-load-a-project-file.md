[Documentation](../README.md) › UC-071

# UC-071: Export a project's tables, and import a file

**What it is for:** moving a project's tables to another project, and bringing in a project that lived in Excel, as a JSON project file or as a project workbook (FR-57, BR-43, redix-api #193 R13, #199). Export hands over the project's tables as one JSON file, or as a workbook to fill. Import adds to a project everything in a file that it lacks, and changes or removes nothing it holds (R16). A file may also carry entries: their rows are recorded and approved through the same rules as Add entry, its actual balances are entered and its report is issued. One refusal, and nothing is saved.
**Who uses it:** whoever holds `ImportProjectFile` to import and `ExportProjectFile` to export, which the release 1 baseline (00074) gave every holder of the retired `ManageProjectFiles` (D1; UC-073 D2; redix-api #208 R3), into an approved project not finished. A file that carries entries, contracts, balances or a report also needs what recording them by hand does - `RecordEntries`, `RecordRevenue`, `ChargeAnyAccount`, `ApproveEntries`, `ReconcileAccounts` and `GenerateReports`, over every table (the owner, 24 Nov 2026, findings row 342) - and a project that holds no entry yet (D4, D10).
**Issue:** redix-api #132 "Load a project's JSON file into REDIX: its structure, entries, actual balances and last report", and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the file's first shape is redix-api #130's.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/project-file/json` | `ExportProjectFile` | `200` the project's tables, `application/json`; `403` |
| `GET /projects/{projectId}/project-file/xlsx` | `ExportProjectFile` | `200` the project's tables as a project workbook (redix-api #199 R6); `403` |
| `POST /projects/{projectId}/project-file?preview=true` with the file as a form's `file` | `ImportProjectFile` | What the import would answer, with nothing saved |
| `POST /projects/{projectId}/project-file` with the file as a form's `file`, as every file the app sends, so its upload waits as long as a file may (UC-070) | `ImportProjectFile` (D1) | the file a JSON project file or a project workbook (`.xlsx`, told by its first bytes, redix-api #199 G1); `200` `{ adds: [{ part, count }], entries, tables, report }`: how many of each part it added, how many entries were recorded and approved, in how many tables, and the report issued, 0 for none; `400` `notAProjectFile`, `projectFileTooOld` or `newerVersion`, nothing read (AC-57.9), and `notAProjectFile` for a workbook not laid out as one; `403` `needsWhatLoadingDoes` for a file that carries entries and a caller who may not record them; `409` `projectHasEntries` for such a file into a project holding an entry (AC-57.3); `400` `rowsRefused` with every refusal under `rows`, nothing saved (AC-57.5); `403` without `ImportProjectFile` (AC-57.2); `409` `projectFinished` |

A part is `categories`, `items`, `tables`, `columns`, `choices`, `accounts`, `paymentMethods`, `suppliers` or `actualBalances`.

A refusal under `rows` says where it is, by the file's names: `category`, `item`, `table` - or a column's name - and `row`, the row's place in its table counted from 1, as the sheet's «#» counts it, 0 for the part itself; then `owner`, whose rule refused it, which says whose words the app shows (D14): `entry` for Add entry's codes (`expenses.*`), `structure` (`categories.*`), `column`, `account`, `contract`, `supplier`, `paymentMethod`, `reconciliation`, or `file` for the import's own, `accountNotInProject`, `attachmentNotInFile`, `unknownChoice`, `columnHoldsOther`, `unknownColumn` and `reportAlreadyIssued` (`projects.loadFile.*`); then `code`, and the `value` and `column` a code names.

## How it imports

One change, `changes.Writer.Run`, holds everything in one transaction; a refusal anywhere returns before it commits, so nothing is saved (D3). A preview does the same and is undone at the end. The import holds no rule of its own: each part goes to the owner that takes it by hand.

| Part | Owner | When the project lacks it |
| --- | --- | --- |
| A column, a list column with its choices | `structure.AddColumn`, `structure.CreateChoice` | Added at the project's end, a choice it lacks added to its list column (G6); one of the same name holding something else is refused, `columnHoldsOther` (G7); a fact of the entry is the project's column of it, whatever its name (redix-api #196 G4) |
| A main category, an item | `structure.AddCategory`, `structure.AddItem`; found by name on its side, an item within its category or among those standing alone | Added at the end (D5, D13) |
| A table | `structure.AddTable` for a named one, ticking its columns by their names, the fixed ones whether named or not; one without a name is the item's own (redix-api #193 R30, #196 R7) | Added (D5); a column neither the file nor the project holds is `unknownColumn` |
| A bank account | `accounts.Add` | Added; a cash custody belongs to a person of one project and is never added (D12) |
| A payment method | `settings.CreatePaymentMethod`, paying from the accounts it names that the project has (D13) | Added |
| A supplier | `suppliers.Add` | Added |
| A contract's payments | `contracts.Add`, named by the table's name, its value `contractAmount`, none set when it holds no number; it adds no supplier (redix-api #197 R7) | Added (D6) |
| A row | `entries.Record`, telling no decider, then `entries.Approve` in the caller's name; it counts as approved from the file's report time, while its History lines keep the moment of the import (D7, D12). The rows are recorded by their date, then in the file's order, so each takes its «رقم القيد» in the calendar's order (redix-api #128 D6) | - |
| The actual balances | `accounts.Enter`: one reconciliation, a difference staying visible (D8) | An account the project lacks is `accountNotInProject` (D6); a balance that is not an amount is `invalidAmount` under the reconciliation's words, naming its account (#125) |
| The report | `reports.Issue` with the file's number and time; none for a file with none (D9) | A number the project issued already is `reportAlreadyIssued`, found before anything is saved |

## The file

Every part names another by its name, so a file fits any project. What is worked out is not in it.

```
{ format: "redix.project", version: 5, project: "<name>",
  report?: { number, date: "yyyy-MM-dd", time: "HH:mm" },
  columns: [ { name, holds, showInReports, choices?: [ { name, isDisabled? } ] } ],
  categories: [ { name, isRevenue, isDisabled?, items: [ { name, side, isDisabled?,
      tables: [ { name, kind?, columns: [ { name, isRequired? } ], contractAmount?, capitalTable?, rows?: [ { <column name>: value } ] } ] } ] } ],
  accounts: [ { name, type?, isDisabled?, actualBalance? } ],
  paymentMethods: [ { name, isDisabled?, paysFrom: [ <account name> ] } ],
  suppliers: [ { name, vatNumber?, mobile?, isDisabled? } ] }
```

| Part | How it is read |
| --- | --- |
| `categories` | A main category with its items; with no name, an item standing alone (R19) |
| `columns` | The project's columns in their order, a list column with its choices (redix-api #196 R2, D4); a table ticks them by name, and holds the four fixed ones whether it names them or not (R7); the movement type only when it names it (redix-api #211 D7); a toggle's «نعم» sets it on (#211 R9) |
| `rows` | A value under each column's name; of a list, its choice's name; of «نوع الحركة», «إضافة مبلغ» or «سحب مبلغ», and the amount above zero (redix-api #211 D2, UC-013) |
| `report` | Its number, and its date and time in the project's zone; a file with none, or numbered 0, issues no report (D9) |
| `project` | Not read: the project is the one the manager chose (G1) |

An export writes the project's columns, lines, tables with the columns each ticks, bank accounts, payment methods and approved suppliers, the disabled ones too, each saying so. It writes no entry, contract, person, custody or balance. A file of version 1 to 4 is refused `projectFileTooOld`, since it names column sets and lists (D14, redix-api #196 AC-11).

### The workbook (redix-api #199)

A project workbook is the project file written as sheets: it is read into the same file and brought in by the same Import, so it holds no rule of its own. Every sheet is one list of the file, a header row of the translations' Arabic words whatever the app's language (R9), then one row per member; a list inside a part is one row per member, its part's names repeated. A yes is «نعم», empty is no; a side, a table's kind, what a column holds and an account's type are the words the app shows for them. Sheets the layout does not name are ignored, so a person may keep notes in the workbook. Export writes it with the project's tables, a sheet per table headed by «#» and its columns, a list's cells choosing from its offered choices (the hidden «القوائم»), a date's showing `yyyy-mm-dd`, and an empty «التقرير». A workbook that unzips past 64 MB, or past 16 MB in one part, is `notAProjectFile` before any sheet is read (R8).

| Sheet | Columns, in order | One row per | The file's part |
| --- | --- | --- | --- |
| «البنود» (required) | التصنيف الرئيسي · إيراد · التصنيف معطل · البند · الجانب · تظهر النسب · البند معطل · الجدول · النوع · قيمة العقد · العمود · مطلوب · الورقة | Column a table ticks (a table ticking none, an item with no table or a category with no item: one row, the rest empty) | `categories[].items[].tables[].columns[]` |
| one sheet per table, named in «الورقة» | # · then a header per column, by the column's name | Row of the table | `tables[].rows` |
| «الأعمدة» | العمود · يحمل · يظهر في التقارير · الخيار · الخيار معطل | Choice of a list column (any other column: one row, «الخيار» empty) | `columns[]` |
| «الحسابات» | الحساب · النوع · معطل · الرصيد الفعلي | Account | `accounts[]` |
| «طرق الدفع» | طريقة الدفع · معطلة · تدفع من | Account it pays from (none: one row, «تدفع من» empty) | `paymentMethods[]` |
| «الموردون» | المورد · الرقم الضريبي · الجوال · معطل | Supplier | `suppliers[]` |
| «التقرير» | رقم التقرير · التاريخ · الوقت | The report, one row, or none | `report` |

A workbook with no «البنود», a sheet of the layout lacking one of its headers, or a value written in a word no value has, is `notAProjectFile`. A table's ticks and required flags are carried by «البنود»; its sheet's header only says where each value is, so a header its table does not tick is `unknownColumn`, as a JSON row's unknown name is (D7). A sheet «البنود» names that the workbook lacks is `sheetMissing`, and a sheet heading a column twice `columnTwice`, each listed under `rows` with its category, item and table (D8). A date is read as its cell shows it: one typed another way than `yyyy-mm-dd` is refused on its row by Add entry's `invalidDate`, whose words name the date, as a JSON row's is; a value a column refuses names that column.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| redix-api #128 D6: a loaded file's rows are numbered by their date, then the file's order, not the order of its tables | `projectfile.Importer.Import` | `LoadAProjectFileTest.aLoadedFilesRowsAreNumberedByTheirDateThenTheFilesOrderNotTheOrderOfItsTables` |
| AC-57.9: a file that is not a REDIX project file, or is not laid out as one, is refused with `notAProjectFile`, and nothing is read; one of an earlier version with `projectFileTooOld`, one of a newer with `newerVersion`, before its shape is read (redix-api #193 D14, #196 AC-11) | `projectfile.read` | `LoadAProjectFileTest.aFileThatIsNotARedixProjectFileOrIsOfAnOlderVersionIsRefusedAndNothingIsRead`, `LoadAProjectFileTest.aFileOfANewerVersionIsRefusedBeforeItsShapeIsRead` |
| R13, R16, redix-api #196 R14: a project's export is a file of version 5, and its tables, imported into another, are the same there, and add nothing the second time | `projectfile.Export`, `projectfile.Importer.Import` | `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| R16: an import only adds to what the project holds: nothing is renamed, changed or removed | `projectfile.Importer.Import` | `LoadAProjectFileTest.anImportAddsWhatTheProjectLacksAndRenamesAndRemovesNothing`, `LoadAProjectFileTest.aPreviewSaysWhatTheImportWouldAddAndSavesNothing`, `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| One import runs at a time, whichever door asks, the app's or the web's: another, a preview too, waits in a queue and starts when it finishes, and is never refused for waiting; one whose request is gone while it waited does not run (the owner, 30 Dec 2026, redix-api #232) | `projectfile.Importer.Import`, `projectfile.NewImporter` | `LoadAProjectFileTest.twoImportsAskedAtOnceEachRunInTurnAndBothFinish` |
| redix-api #193 D12, D13: the export carries the bank accounts, never a cash custody, which belongs to a person of one project; each payment method with the accounts it pays from by name; and the approved suppliers | `projectfile.Export` | `LoadAProjectFileTest.theExportCarriesTheBankAccountsThePaymentMethodsWithTheirAccountsAndTheSuppliersButNoCashCustody` |
| D10: a file of tables alone needs `ImportProjectFile` alone, and comes into a project that holds entries | `projectfile.refuseRecording` | `LoadAProjectFileTest.aFileOfTablesAloneNeedsTheFilesPermissionAloneAndComesIntoAProjectHoldingEntries` |
| D7, BR-43: an entry recorded for a project file passes every check of Add entry and keeps its decision, and tells no decider, while Add entry tells them | `entries.Recorder.Record` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved`, `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheLoadersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| D9, AC-57.7: a report is issued with the number and the time it is given, and the next one follows it | `reports.Issue` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsCapitalItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| AC-57.1, R13, D5, D6, D7, D13: a file brings its missing columns and choices, categories, items, tables, accounts, contracts, suppliers and payment methods, and every row is recorded and approved in the name of whoever loads the file, telling no decider | `projectfile.Importer.Import` | `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheLoadersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| AC-57.6: after the load the summary, its revenue, its expenses and its surplus equal the file's | `projectfile.Importer.Import` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsCapitalItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| AC-57.7, AC-57.8, D9: the file's report is issued with its number and time, the next follows it, and its actual balances are the latest reconciliation | `projectfile.Importer.Import`, `reports.Issue`, `accounts.Enter` | `LoadAProjectFileTest.afterTheLoadTheSummaryItsRevenueItsCapitalItsExpensesAndItsSurplusEqualTheFiles`, `LoadAProjectFileTest.theFilesReportIsIssuedWithItsNumberAndTimeAndItsActualBalancesAreTheLatestReconciliation` |
| D12: no imported entry shows as new, while one approved after the import does | `entries.Approve` | `LoadAProjectFileTest.aFileLoadsItsMissingStructureAndEveryRowApprovedInTheLoadersNameTellingNoDecider`, `LoadAProjectFileTest.aProjectFileBringsItsMissingPartsAndSaysHowManyOfEach` |
| AC-57.2: without `ImportProjectFile` the route answers 403 and nothing is saved | `projectfile.Map` | `LoadAProjectFileTest.withoutImportProjectFileTheRouteAnswers403AndNothingIsSaved`, `ArchiveAndRetrieveAProjectTest.withoutTheirPermissionsNeitherTheArchiveNorTheRetrieveAnswers` |
| Findings row 342: a file that carries entries records them paid from the project's accounts, approves them, records the real balances and issues the report in the caller's name, so it also needs `RecordEntries`, `RecordRevenue`, `ChargeAnyAccount`, `ApproveEntries`, `ReconcileAccounts`, `GenerateReports` and every table; without them it is refused `needsWhatLoadingDoes`, and nothing is saved. Row 428, Load file gray without them: retired, importing is open to whoever holds `ImportProjectFile` (redix-api #193 D10, #208 R3) | `access.Access.LoadsProjectFiles`, `projectfile.refuseRecording` | `LoadAProjectFileTest.loadingAProjectFileNeedsWhatTheFileDoesInTheirNameBesideImportingProjectFiles` |
| AC-57.3: a file that carries entries into a project holding one is refused with `projectHasEntries`. D15, `holdsEntries` on a project: retired (redix-api #193 D10) | `projectfile.refuseRecording` | `LoadAProjectFileTest.aFileThatCarriesEntriesIsRefusedIntoAProjectHoldingOne` |
| AC-57.4, AC-57.5, R16, G3: a row Add entry refuses keeps its code, every refusal is listed with its place, a file named in a row is `attachmentNotInFile`, and nothing is saved | `projectfile.Importer.Import`, `entries.Recorder.Record` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| G4, G7: a choice the column's list does not have is `unknownChoice`, naming the value and the column; a column of the file that holds something else in the project is `columnHoldsOther` | `projectfile.Importer.Import` | `LoadAProjectFileTest.aColumnOfTheFileThatHoldsSomethingElseInTheProjectIsRefusedAndNothingIsSaved`, `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| #196 G4, findings row 467: a column of the file holding a fact of the entry the project holds under another name is the project's column; the file's ticks and its rows' values go to it, and no column is added | `projectfile.importing.column` | `LoadAProjectFileTest.aFileNamingAFactOfTheEntryOtherwiseLoadsItIntoTheProjectsOwnColumn` |
| D14: a part its owner refuses is listed with that owner's code, and nothing is saved | `projectfile.Importer.Import` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| AC-57.8, D6: an account of the actual balances the project lacks is `accountNotInProject`, and nothing is saved | `projectfile.Importer.Import` | `LoadAProjectFileTest.aRowAddEntryRefusesKeepsItsCodeEveryRefusedRowIsListedAndNothingIsSaved`, `LoadAProjectFileTest.aChoiceASupplierAMethodOrAnAgreementNobodyHasIsAnUnknownChoiceNamingItsColumn`, `LoadAProjectFileTest.aPartItsOwnerRefusesIsListedWithItsOwnersCodeAndNothingIsSaved` |
| #125: an actual balance that is not an amount is `invalidAmount`, owned by the reconciliation and naming its account, where it was read as 0; nothing is saved | `projectfile.Importer.Import` | `LoadAProjectFileTest.anActualBalanceThatIsNotAnAmountOrOfMoreThanTwoDecimalsIsRefusedNamingItsAccountAndNothingIsSaved` |
| AC-29.3: a file whose report the project already issued is `reportAlreadyIssued`, listed before anything is saved; one whose number it has not issued loads beside the reports before it | `projectfile.Importer.Import` | `LoadAProjectFileTest.aFileWhoseReportNumberTheProjectHasNotIssuedLoadsBesideTheReportsBeforeIt`, `LoadAProjectFileTest.aFileWhoseReportTheProjectAlreadyIssuedIsRefusedBeforeAnythingIsSaved` |
| #199 R1, R2, R7: a workbook brings what the JSON file brings, through the same owners, and the summary after it equals the file's; a sheet the layout does not name is ignored | `projectfile.readWorkbook`, `projectfile.Importer.Import` | `LoadAProjectFileTest.aWorkbookBringsItsRowsItsBalancesAndItsReportAsTheProjectFileDoes` |
| #199 R6, R7: a project's tables exported as a workbook, a sheet per table with its lists as drop-downs, imported elsewhere are the same there, and add nothing the second time | `projectfile.writeWorkbook`, `projectfile.Importer.Import` | `LoadAProjectFileTest.aProjectsTablesExportedAsAWorkbookImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| #199 R3, G2: a workbook without «البنود», a list sheet lacking one of its headers, a value in a word no value has, or a file that is not a workbook, is `notAProjectFile`, and nothing is read | `projectfile.readWorkbook` | `LoadAProjectFileTest.aWorkbookNotLaidOutAsAProjectWorkbookIsRefusedAndNothingIsRead` |
| #199 R3, R4: a refused row of a workbook names its category, item, table and «#», and the column whose value was refused, and nothing is saved | `projectfile.Importer.Import` | `LoadAProjectFileTest.aRefusedRowOfAWorkbookNamesItsTableItsRowAndItsColumn` |
| #199 D8: a sheet «البنود» names that the workbook lacks is `sheetMissing`; a sheet heading a column twice is `columnTwice`; nothing is saved | `projectfile.readWorkbook` | `LoadAProjectFileTest.aMissingSheetOrAColumnHeadedTwiceIsListedAndNothingIsSaved` |
| #199 R8: a workbook that unzips past 64 MB is `notAProjectFile` before any sheet is read; one under it loads | `projectfile.workbookLimits` | `LoadAProjectFileTest.aWorkbookPastTheUnzippedLimitIsRefusedBeforeAnySheetIsRead` |

## On the web: Export tables and Import a file (redix-api #175 D3, #193 R13)

Both stand in More info under Close the project, as they do on the app's More info, each gray without its own permission, `ExportProjectFile` or `ImportProjectFile` (the owner, 8 Dec 2026; redix-api #208 R1). Export tables hands the file over at once, named as the app names it. Import a file, gray in a finished project, opens its tab: what importing does, and the file to choose, gray with its reason if the project is finished while the tab is open. Choosing one asks the rule what it would add, and the tab shows it as the app's question does, with Import, which sends the same file again and says what it brought. Refused, it says why in the app's words. A file refused over its rows lists every one of them, as the app's Refused screen does: where each is, and why, in the words of the rule that refused it. Its pages are in `go-backend/web` (`project_files.go`, `project_files.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /project-file/tables` | Export tables | `200` the project workbook (redix-api #199 R6); `404` without `ExportProjectFile` |
| `GET /tab/loadFile` | Import a file | `200` the tab's content |
| `POST /load-file/preview`, `POST /load-file/import` | What the form's `file` would add, or the import itself | `200` the question, or what it brought, or why not with every refusal; `403` without `ImportProjectFile`; `404` with no project open |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Import a file asks what it would add, then adds it, and lists every refusal with its place and its owner's words, nothing saved; its file is gray in a finished project, and each button is gray for whoever lacks its permission (AC-57.5, AC-58.8, redix-api #193 R13, #208 R1) | `projectfile.Importer.Import`, `web/projectfiles.site.loadFile` | `redixweb.ProjectFilesTest.importAFileListsEveryRowItWasRefusedForAndSaysWhenThereIsNothingToAdd`, `redixweb.ProjectFilesTest.aFileIsImportedOnceItsPreviewIsConfirmedAndAddsNothingTheSecondTime` |
| Each of the project's files on More info follows its own permission: Export tables and Import work for whoever holds `ExportProjectFile` and `ImportProjectFile`, Archive and Retrieve stay gray without theirs, each saying what it needs (redix-api #208 R1, R3) | `web/projectinfo.projectInfoPage`, `web/shell.FileLink` | `redixweb.ProjectFilesTest.eachOfTheProjectsFilesFollowsItsOwnPermission` |
| #199 R6, web: Export tables hands the workbook, and Import a file, which takes `.json` and `.xlsx`, reads it back adding nothing | `web/projectfiles.site.tablesFile`, `web/projectfiles.site.loadFile` | `redixweb.ProjectFilesTest.exportTablesHandsTheWorkbookAndImportReadsItBackAddingNothing`, `redixweb.ProjectFilesTest.loadFileTakesAJsonFileOrAWorkbookAndRefusesOneThatIsNoProjectFileWithItsWords` |
| #199 R4, web: a refused workbook lists every row with its place | `web/projectfiles.site.loadFile` | `redixweb.ProjectFilesTest.importAWorkbookListsEveryRefusedRowWithItsPlace` |
| The one rule for gzip both ways, web: a project file whose upload is over 1 KB is sent gzipped, previewed and imported as before; an upload of 1 KB or less goes as it is (the owner, 30 Dec 2026, redix-api #232) | `web/shell.gzipBodies` | `redixweb.ProjectFilesTest.aProjectFileOver1KbIsSentGzippedAndImportsAsBefore`, `redixweb.ProjectFilesTest.anUploadOf1KbOrLessIsSentAsItIs` |
