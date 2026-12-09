[Documentation](../README.md) › UC-013

# UC-013: Manage columns

**What it is for:** deciding what an entry asks and what a report prints, without a code change (FR-41). A project keeps one list of columns of its own, and each table ticks the ones it asks (redix-api #196 R2, R3).
**Who uses it:** whoever holds `AddColumns`, `EditColumns` or `DeleteColumns` in the project, each its own change (redix-api #208 R3). Everyone with access reads them.
**Issue:** redix-api #196 "Setup made simple: main categories, items and columns each a page, a table picks its columns in a popup", after #31 and #193; the app side is redix-app #32, and since redix-app #126 "Setup only on the web: the app shows main categories, items and columns read only, and keeps export and import" every change here comes from the web, and since 7 Dec 2026 the app has no screen of them at all (redix-app 1d88ad6); it reads only what entry offers.

## How it fits together

**A column is the project's. A table ticks the columns it asks, and says for each whether its entries must give it** (redix-api #196, the owner, 6 Dec 2026).

**A column** has one name in every table that ticks it (D5), what it holds, whether reports print it, and its place in the project's one order, which every table, Add entry and the reports follow (D3). What it holds is chosen when it is made and never changes (BR-21, D6).

| What it holds | Kept | In a project |
| --- | --- | --- |
| Text, a number, an amount of money, a date, a choice of its list | Under the column's key, in the entry's `ColumnValues` | Any number of them |
| The entry's date, its description, its movement type, its account, its amount | In the entry's own place; the movement type is the amount's own sign | The five fixed columns: one of each, every table ticks them, always printed. Renamed and moved, never removed (R7, BR-20) |
| The supplier, the payment method, the part of the contract, the file | In the entry's own place | One of each, or none (G4) |

**The fixed columns.** A project approved has the five: «التاريخ», «الوصف», «نوع الحركة», «الحساب» and «المبلغ» (R7, D7). Every table holds them, locked. The date, the movement type, the account and the amount are required in every table whatever is sent; the description is required in the tables that tick it so (R8, R13), and a deduction is refused without one in any table (G8).

**The movement type**, «نوع الحركة», is «إضافة مبلغ» or «سحب مبلغ», and alone decides whether an entry's amount is added to its table or taken out (#193 R47, R48, R49). It starts empty on a new entry, and the amount is always typed above zero.

**A list column** keeps its choices itself, in their order (D4). Each choice has an id and a name, and moves no amount. An entry keeps the id of the choice it chose, so a choice keeps its entries whatever it is called. A choice is stopped and offered again, never deleted, so no entry points at nothing.

**Unticking and removing.** A table that unticks a column whose values some of its entries hold says how many first, then takes those values from that table's entries alone (G1). Removing a column from Columns says which tables tick it and how many entries hold it, then takes it from every table and its values from every entry (G3). Either way, what an entry keeps in its own place - the supplier, the payment method, the file - stays on it (D2), and the History keeps what was. A column's new name reaches every table that ticks it, and its Edit says so first (G2).

A column's key is drawn at random when the column is made, and no code names one (#193 R15, R20). What an entry asks is read from the columns its table ticks alone.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/columns` | `ReadProject` | `200` the project's columns in their order: `{ id, key, name, holds, isRequired, showInReports, choices: [{ id, name, isOffered }] }`, `isRequired` true for the four the description aside |
| `POST /projects/{projectId}/columns` with `{ name, holds, showInReports, choices: [name] }` | `AddColumns` | `201` `{ id }`, the column last, a list column with its choices, blank ones left out, all of it or nothing; `400` `invalidName` or `invalidHolds`; `409` `columnNameTaken`, `holdsTaken` for a second column of one fact, or `choiceNameTaken` |
| `PUT /projects/{projectId}/columns/{columnId}` with `{ name, showInReports }` | `EditColumns` | `200`, the name in every table that ticks it; `400` `invalidName`; `404`; `409` `columnNameTaken`, or `fixedColumn` for a fixed one taken out of the reports |
| `POST /projects/{projectId}/columns/reorder` with `{ ids }`, every column | `EditColumns` | `200`; `400` `invalidOrder` |
| `GET /projects/{projectId}/columns/{columnId}/use?tableId=` | `DeleteColumns` | `200` `{ tables, entries }`: how many tables tick it and how many entries hold a value of it, of the one table `tableId` names when it is given; `404` |
| `DELETE /projects/{projectId}/columns/{columnId}` | `DeleteColumns` | `200`, gone from every table and its values from every entry; `404`; `409` `fixedColumn` |
| `POST /projects/{projectId}/columns/{columnId}/choices` with `{ name }` | `EditColumns` | `200`, the choice last and offered; `400` `invalidName`, or `invalidHolds` for a column not a list's; `404`; `409` `choiceNameTaken` |
| `PUT /projects/{projectId}/columns/{columnId}/choices/{choiceId}` with `{ name, isOffered }` | `EditColumns` | As adding one |
| `POST /projects/{projectId}/columns/{columnId}/choices/reorder` with `{ ids }` | `EditColumns` | `200`; `400` `invalidOrder`; `404` |

A table ticks its columns through its own routes ([UC-012](UC-012-categories-and-items.md)): `columns: [{ columnId, isRequired }]`, `unknownColumn` (400) for one the project does not hold. Every change also answers `409` `projectFinished` in a finished project. `holds` is `text`, `number`, `money`, `date`, `list`, `entryDate`, `description`, `movement`, `account`, `entryAmount`, `supplier`, `paymentMethod`, `agreement` or `file`.

## Tables

| Table | Holds |
| --- | --- |
| `project_columns` | A project's columns: key, name, what it holds, printed, place; one of each fact of the entry |
| `column_choices` | A list column's choices: name, whether offered, place |
| `table_columns` | The columns a table ticks, each with whether its entries must give it |

## Rules and where they live

The API's tests are in redix-api-automation, `redixapi.ManageColumnsTest` most of them; the web's in redix-web-automation, `redixweb.ColumnsTest` and `redixweb.StructureTest`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R7, D7: an approved project has the five fixed columns, in that order, and each of its tables ticks them | `structure.AddFixedColumns`, `structure.TableColumns` | `StructureTest.aNewProjectsFirstTableHoldsTheFiveFixedColumnsAlone`, `ManageCategoriesAndItemsTest.aNewProjectHoldsNoItemAndTheFiveFixedColumnsAlone`, `RecordACreditNoteOrADeductionTest.theMovementTypeIsAColumnEveryTableTicksWithNoListOfItsOwn` |
| R7, BR-20: a fixed column is renamed and moved, never removed nor taken out of the reports | `structure.EditColumn`, `entries.DeleteColumn` | `ColumnsTest.theFiveFixedColumnsAreMarkedFixedAndNoneOfThemIsRemoved`, `ColumnsTest.aFixedColumnIsRenamedAndMovedAndStaysFixedAndInTheReports`, `ManageColumnsTest.theFixedColumnsAreRenamedAndMovedAndStayInTheReports`, `ManageColumnsTest.everyColumnIsRemovedButTheFiveFixedOnes` |
| R8, R13: the date, the movement type, the account and the amount are required in every table, the description where the table ticks it so | `structure.TableColumns` | `StructureTest.aTableHoldsTheFiveFixedColumnsLockedTheFourBesidesTheDescriptionRequiredAndLocked`, `ManageColumnsTest.everyTableRequiresTheDateTheMovementTypeTheAccountAndTheAmountAndTheDescriptionWhereItSaysSo` |
| R2: a column is added last with its kind, renamed and removed; its name is required, the API's longest at most, taken once in the project | `structure.AddColumn`, `structure.EditColumn`, `entries.DeleteColumn` | `ColumnsTest.aColumnIsAddedEditedAndRemovedAskedFirstFromItsPanelEachInThePopup`, `ColumnsTest.aColumnNameIsRequiredItsLongestTheApisAndTakenOnceInTheProject`, `ManageColumnsTest.aColumnIsAddedLastRenamedAndRemoved`, `ManageColumnsTest.aColumnNeedsANameOfAtMost100CharactersThatTheProjectHasNot`, `ManageColumnsTest.aNewColumnGoesLastInTheProjectsOneOrder` |
| G4: a fact of the entry is one column of the project, offered again once its column is removed | `structure.AddColumn` | `ColumnsTest.aFactOfTheEntryTheProjectHoldsIsNotOfferedAgainAndIsOnceItsColumnIsRemoved`, `ManageColumnsTest.theProjectHasOneColumnOfEachFactOfTheEntryAndAnyNumberOfValues` |
| What a column holds never changes (BR-21, D6) | `structure.EditColumn`; no request carries it | `ColumnsTest.aColumnIsAddedEditedAndRemovedAskedFirstFromItsPanelEachInThePopup`, `ManageColumnsTest.whatAColumnHoldsNeverChanges` |
| R3: Add entry asks the columns its table ticks, and no other | `entries.refusal`, `structure.ColumnsOf` | `ColumnsTest.aColumnNoTableTicksIsNotOnAddEntryAndIsOnceItsTableTicksIt`, `ManageColumnsTest.twoTablesOfOneItemEachAskTheColumnsTheyTickAndNoOther`, `RecordAPurchaseExpenseTest.aValueForAColumnItsTableDoesNotTickIsRefused` |
| R8: a column a table ticks required is asked on Add entry, and an entry without it is not sent | `entries.refusal` | `ColumnsTest.aColumnTickedRequiredInItsTableIsAskedOnAddEntry`, `RecordAPurchaseExpenseTest.aColumnItsTableMakesRequiredIsAskedWhenSending`, `RecordAPurchaseExpenseTest.aRequiredColumnIsAskedOfItsTableAloneWhenSending`, `ManageColumnsTest.everyTableAsksTheAccountAndAnEntryIsNotSentWithoutIt` |
| D3, BR-20: the project's one order is every table's, Add entry's and the reports'; an order names every column exactly once | `structure.ReorderColumns` | `ColumnsTest.theColumnsMoveWithAltAndTheArrowsAndKeepTheirPlaces`, `ColumnsTest.addEntryAsksTheColumnsInTheirOrder`, `ManageColumnsTest.anOrderMustNameEveryColumnOfTheProjectExactlyOnce` |
| R2: a column out of the reports leaves the item's report | `reports`, reading `showInReports` | `ColumnsTest.aColumnTakenOutOfTheReportsLeavesTheReportOfTheItem`, `ManageColumnsTest.aColumnThatIsNotAFixedOneIsRenamedTakenOutOfTheReportsAndRequiredByItsTable` |
| D4: a list column keeps its choices in order; a choice is renamed, stopped and offered again, never deleted, and one stopped is not offered | `structure.AddColumn`, `structure.EditChoice`, `structure.ReorderChoices` | `ColumnsTest.aListColumnIsAddedWithItsChoicesAsManyAsItNeedsAndAChoiceIsRenamed`, `ColumnsTest.aChoiceNoLongerOfferedIsNotOnAddEntry`, `ColumnsTest.addEntryOffersTheChoicesInTheOrderTheyAreMovedToARenamedOneByItsNewName`, `ManageColumnsTest.aListColumnGainsChoicesKeepsThemInTheirOrderAndIsReordered`, `ManageColumnsTest.aChoiceIsRenamedStoppedAndOfferedAgainAndNeverDeleted`, `ManageColumnsTest.anEntryCanHoldTheChoiceAListColumnGained` |
| D4: a choice's name is taken once in its column, and a blank one of a new list column is left out | `structure.CreateChoice`, `structure.EditChoice`, `structure.AddColumn` | `ColumnsTest.aChoiceRenamedToATakenNameKeepsItsOwn`, `ColumnsTest.aBlankChoiceOfANewListColumnIsLeftOutAndOneTakenAwayIsNotAdded`, `ManageColumnsTest.aChoicesNameIsTakenOnceInItsColumnAndFreeInAnother`, `ManageColumnsTest.aListColumnIsAddedWithItsChoicesOrNothingIsAndABlankChoiceIsLeftOut` |
| D4, findings row 464: a new list column opens with one empty choice; a text column with none | `web.typedColumnOf` | `ColumnsTest.aNewListColumnOpensWithOneEmptyChoiceAndATextColumnWithNone` |
| G2, D5: a column's name is one in every table, and its Edit names the tables it reaches first | `structure.EditColumn` | `ColumnsTest.aColumnSaysWhichTablesTickItAndItsRenameSaysSoFirstAndReachesEachOfThem`, `ManageColumnsTest.aColumnSaysHowManyTablesTickItAndHowManyEntriesHoldItsValue` |
| G1: unticking a column whose values entries hold says how many first, then takes the values from that table's entries alone | `entries.EditTable`, `entries.UseOf` | `StructureTest.untickingAColumnWhoseValuesEntriesHoldAsksFirstThenTakesTheValuesFromThatTableAlone`, `ManageColumnsTest.untickingAColumnTakesItsValuesOffThatTablesEntriesAlone` |
| G3, D2: removing a column says its tables and entries first, then takes it from every table and its values from every entry; a fact stays on the entry; the History keeps what was | `entries.DeleteColumn`, `entries.UseOf` | `ColumnsTest.removingAValueColumnSaysHowManyTablesAndEntriesLoseItAndRemovingAFactSaysTheEntriesKeepIt`, `ManageColumnsTest.removingAColumnTakesItFromEveryTableAndItsValuesOffEveryEntry`, `ManageColumnsTest.whatAnEntryKeepsInItsOwnPlaceStaysOnItWhenItsColumnIsRemoved`, `RecordAPurchaseExpenseTest.aRemovedColumnIsNoLongerAsked` |
| A removed column's name is free again | `structure.AddColumn` | `ColumnsTest.aColumnAddedWhereAnotherWasRemovedTakesItsName`, `ManageColumnsTest.aRemovedColumnCanBeRemovedOrChangedNoMoreAndItsNameIsFreeAgain` |
| R47, R48: every entry says its movement type, its amount typed above zero, and that alone decides whether it is added or taken out | `entries.refusalOfTyped`, `entries.amountOf` | `RecordACreditNoteOrADeductionTest.theMovementTypeDecidesTheTotalsDirection`, `RecordAPurchaseExpenseTest.anEntryWithNoMovementTypeIsRefused`, `ManageColumnsTest.aChoiceOfAListMovesNoAmount` |
| redix-api #129, R5: a value fits its column or is refused naming it; an entry keeps the id of the choice chosen | `structure.Column.Accepts` | `ManageColumnsTest.aValueThatFitsItsColumnIsKept`, `ManageColumnsTest.anEntryKeepsTheIdOfTheChoiceChosenAndIsRefusedItsName`, `RecordAPurchaseExpenseTest.aValueThatDoesNotFitItsColumnIsRefusedNamingIt`, `RecordAPurchaseExpenseTest.everyValueAColumnCannotHoldIsRefusedNamingIt` |
| R15, R20: nothing of a project's columns is written in the code but the five fixed ones | The whole code | Read, not run |
| BR-26, R4: an issued report keeps its own copy of its columns, whatever becomes of them after | `reports.Issue` | `IssueANumberedPeriodicReportTest.anEntryApprovedLaterLeavesTheIssuedReportAsItWasAndIsNewInTheNext` proves its figures; its copy of the columns is read, not run |
| BR-33: everyone with access reads, each change needs its own permission, one project's route never reaches another's, and a finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, `structure.columnIn` | `ColumnsTest.whoeverDoesNotSeeTheStructureGetsNoneOfItsPagesByTheirAddressesAndChangesNothing`, `ColumnsTest.aFinishedProjectKeepsItsColumnsAsTheyAre`, `ManageColumnsTest.everyoneWithAccessReadsTheColumnsAndOnlyWhoeverHoldsAColumnPermissionChangesThem`, `ManageColumnsTest.aRouteOfOneProjectNeverReachesAnothersColumns`, `ManageColumnsTest.aFinishedProjectRefusesEveryChangeOfItsColumnsAndStaysReadable` |
| Every change is a line of the History | `structure.change` | `ManageColumnsTest.everyChangeOfAColumnAndAChoiceIsInTheHistory`, `ManageCategoriesAndItemsTest.aChangedSideIsInTheHistoryOldAndNew` |
| Column sets, set columns, a table's own columns and the project's lists (#193 R9, R11, R23, R43 to R46, R51 to R60, AC-41.3): **retired** 6 Dec 2026 (redix-api #196), read the rows above | | |

## On the web: Columns (redix-api #196)

Columns is a page of its own in the side menu, gray without seeStructure: New column, gray in a finished project, then the project's columns in their one order, each row with its name, Fixed for the five, its kind, In reports and how many tables tick it. A row moves by dragging it or with Alt+Up and Alt+Down (D3). A row opens the column in the details panel: its kind, whether reports print it, its choices, the tables that tick it, and Edit and Remove; a fixed column offers Edit alone. New column and Edit open in the popup: the name, the kind - on New column only, a fact the project holds already not offered (G4) -, In reports - locked for a fixed one -, and a list column's choices, each named, offered or not, added and taken away there, a new list column opening with one empty choice (D4). Edit names the tables the new name reaches (G2). Remove is asked first in the popup, naming the tables and the entries that lose the column, or saying that the entries keep a fact (G3, D2). The pages are in `go-backend/web` (`columns.go`, `columns.templ`, the popup in `setup.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/columns` | The project's columns | `200` the tab's content, or alone why it is refused without `SeeStructure`, its menu item gray |
| `GET /details/column/{id}` | A column in the details panel | `200` the panel, Edit and Remove gray without their permissions; `404` without `SeeStructure`, or for one the project does not hold |
| `GET /popup/column/{id}` | New column (`id` `new`) or a column's Edit; `?asking=remove`, its removal asked first; drawn again as typed when its kind changes or a choice is added or taken away | `200` the popup; `404` as above |
| `POST /column/new/add`, `POST /column/{id}/edit`, `…/{id}/remove` | Keeps New column, an Edit, or removes a column | `200`: the popup closed, Columns and the column's panel drawn again, no panel once removed; or the popup saying why not, as typed; `403` without the action's own permission; `404` for an action there is none of |
| `POST /column/reorder`, `POST /column/{id}/choices/reorder` | Keeps the order of the columns, or of a list column's choices (`ids`, comma-separated) | `200` Columns, saying why above the rows when refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R2, R5: a column is added, edited and removed, asked first, each in the popup; Cancel and ✕ change nothing | `web.site.keepColumn` | `ColumnsTest.aColumnIsAddedEditedAndRemovedAskedFirstFromItsPanelEachInThePopup`, `ColumnsTest.cancelAddsNoColumn`, `ColumnsTest.cancelKeepsAColumnWhoseRemovalWasAsked` |
| D3: a column dragged, or moved with Alt and the arrows, keeps its place | `web.site.reorderColumns` | `ColumnsTest.aColumnDraggedKeepsItsNewPlace`, `ColumnsTest.theColumnsMoveWithAltAndTheArrowsAndKeepTheirPlaces` |
| A name is shown as typed, its spaces around it trimmed; the longest is kept whole and the page does not scroll sideways; a name of spaces or a taken one is refused with its words | `naming.Named`, `web.site.keepColumn` | `ColumnsTest.aColumnNameWithSignsIsShownAsItWasTyped`, `ColumnsTest.aNameIsKeptWithoutTheSpacesAroundItAndTakenOnceSo`, `ColumnsTest.theLongestColumnNameIsKeptWholeOneLetterMoreIsNotTypedAndThePageStaysAsWide`, `ColumnsTest.aNameOfSpacesIsRefusedWithItsWordsForAColumnAndAChoice`, `ColumnsTest.aColumnRenamedToATakenOrAnEmptyNameKeepsItsOwnAndCancelChangesNothing` |
| R1, #193 R15, #208 R1: Items and Columns are for whoever holds seeStructure, gray for anyone else; none of their pages answers anyone else | `web.tabNeeds` | `ColumnsTest.whoeverDoesNotSeeTheStructureFindsItemsAndColumnsGray`, `ColumnsTest.whoeverDoesNotSeeTheStructureGetsNoneOfItsPagesByTheirAddressesAndChangesNothing` |
| The page speaks the language chosen | `web.page.words` | `ColumnsTest.theColumnsPageSpeaksEnglishInEnglish` |
| AC-04.1: a finished project shows its columns without handles, New column gray, no Edit and no Remove | `web.page.refusal` | `ColumnsTest.aFinishedProjectKeepsItsColumnsAsTheyAre` |
