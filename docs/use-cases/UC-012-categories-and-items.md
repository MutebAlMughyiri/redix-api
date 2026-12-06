[Documentation](../README.md) › UC-012

# UC-012: Manage categories, items and their tables

**What it is for:** shaping a project's two sides, expenses and revenue (FR-05, FR-38, FR-39): its main categories, its items - the sheets of the report - and their tables, which entries are recorded in and the summary and the periodic report print, in this order. What a table asks is the project's columns it ticks ([UC-013](UC-013-item-columns.md)).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads it.
**Issue:** redix-api #30, #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored" and #196 "Setup made simple: main categories, items and columns each a page, a table picks its columns in a popup"; the app side is redix-app #31.

## How it fits together

**A sheet holds tables. A table has a name and its columns. Nothing else decides what can be recorded in it** (redix-api #193, the owner, 3 Dec 2026).

| Part | What it is |
| --- | --- |
| A side | Expenses or revenue. A main category is of one side, chosen as it is made, and never changes; an item is on one side, changed only while no entry is in it (R18, R19, R21) |
| A main category | A named line of its side, holding items of that side. Its line in the summary is the total of its items, which are not listed under it (R19, R25) |
| An item | A sheet: in a main category of its side, or standing alone, where it is a line of its own (R18). It moves in or out at any time. It is added with its tables, or with none (R21, G13) |
| A table | One of an item's, with a name and the project's columns it ticks, each required or not (R22, #196 R3, R8). One without a name shows its item's (R30). An entry is in one table, so a table holding any is never deleted (G16) |
| A contract | A table of an expense item ticked «عقد», which names its contractor and its value too ([UC-020](UC-020-contracts.md), R24). The tick turns a table into a contract, and back, while no entry is in it (D30). It stands gray for whoever lacks `ManageSettings` (D29) |
| A line | What the summary, the reports, Add entry and the permission ticks list: a main category with its items, or an item standing alone |

«رأس المال» is a revenue item as any other, its tables the people whose money it is: money coming in adds to a table, and «سحب مبلغ» takes out of it (R33, R36, R47). A new project holds no item, and its approval gives it the five fixed columns alone (R34, #196 R7): everything else is added by hand, or imported from another project's file ([UC-071](UC-071-load-a-project-file.md)). An item added shows on its side of the summary from then on, by itself. A new table ticks what the newest table of its side ticks, or the fixed columns alone for the first (#196 G11); a contract, what the newest contract ticks (G10). A column the popup lacks is added on Columns ([UC-013](UC-013-item-columns.md)).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/categories` | `ReadProject` | `200` every line, disabled ones included, the expenses first and each side in the order of the report: `{ id, name, isRevenue, isActive, standsAlone, items: [{ id, name, type, isActive, tables: [{ id, name, kind, columns: [{ columnId, isRequired }] }], showsTablePercentages }] }` |
| `GET /projects/{projectId}/categories/offered?itemType=` | `ReadProject` | `200` the lines an entry of that side may choose from; `400` for another word. The entry use cases call it |
| `POST /projects/{projectId}/categories` with `{ name, isRevenue }` | `ManageStructure` | `201` the category, at the end of its side; `400` `invalidName` |
| `POST /projects/{projectId}/categories/reorder` with `{ ids }`, every line of one side | `ManageStructure` | `200`; `400` `invalidOrder` |
| `PUT /projects/{projectId}/categories/{categoryId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `DELETE /projects/{projectId}/categories/{categoryId}` | `ManageStructure` | `200`; `404`; `409` `categoryHasItems` while it holds an item |
| `POST /projects/{projectId}/items` with `{ name, type, categoryId, tables: [{ name, columns: [{ columnId, isRequired }], isContract, supplierId, value, isOpenValue }] }`, no `categoryId` for one standing alone, no `tables` for none | `ManageStructure`, and `ManageSettings` for a contract among them | `201` the item with its tables, at the end, all of it or nothing (R21); each table holds the fixed columns whether sent or not, the four besides the description required (#196 R7, R8); `400` `invalidName`, `unknownColumn` for a column the project does not hold, or a contract's refusals; `403` a contract without `ManageSettings`; `404` for a category the project does not hold; `409` `itemOfOtherSide` or `tableNameTaken` |
| `PUT /projects/{projectId}/items/{itemId}/category` with `{ categoryId }`, none to stand alone | `ManageStructure` | `200`; `404`; `409` `itemOfOtherSide` |
| `POST /projects/{projectId}/categories/{categoryId}/items/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/items/{itemId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/items/{itemId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `GET /projects/{projectId}/items/{itemId}/tables` | `ReadProject` | `200` the item's tables the caller may see, in the order its sheet prints them: `{ id, name, kind, columns: [{ columnId, isRequired }], count, contract }`, `kind` `table` or `contract`, `count` how many approved entries it holds; `404` |
| `GET /projects/{projectId}/items/{itemId}/tables/new` | `ReadProject` | `200` `{ columns: [{ columnId, isRequired }] }`, the columns a new table of the item ticks first, as the web's popup offers them: what the last table of an item of its side ticks, nothing before the first, the five fixed ones being every table's (#196 G10, G11); `404` |
| `POST /projects/{projectId}/items/{itemId}/tables` with a table as above | `ManageStructure`, and `ManageSettings` for a contract | `201` its id, the table last; `400` `invalidName`, `unknownColumn`, or a contract's refusals; `403`; `404` for an item; `409` `tableNameTaken` |
| `PUT /projects/{projectId}/items/{itemId}/tables/{tableId}` with a table as above | The same | `200`, its name and columns as typed, the values of a column unticked taken off its entries (#196 G1), and ticked a contract its contractor and value; `400` `unknownColumn`; `409` `tableHasEntries` for a tick put on or taken off while an entry is in it (D30) |
| `DELETE /projects/{projectId}/items/{itemId}/tables/{tableId}` | The same | `200`; `404`; `409` `tableHasEntries`, an entry removed since among them (G16) |
| `POST /projects/{projectId}/items/{itemId}/tables/reorder` with `{ ids }`, every table of the item | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `GET /projects/{projectId}/entry-tables` | `ReadProject` | `200` every table an entry may go into (redix-app #84): each active line's items with a table to offer, `{ id, name, standsAlone, items: [{ id, name, isRevenue, tables: [{ id, kind, name, columnKeys, requiredKeys }] }] }`, each item's tables in its sheet's order, `columnKeys` the keys of the columns its entry is asked and `requiredKeys` those the table makes it give (redix-api #196 R8): the tables of expenses and the active contracts to whoever records entries, the tables of revenue to whoever moves money, and none the caller does not see |
| `PUT /projects/{projectId}/items/{itemId}/side` with `{ type }` | `ManageStructure` | `200`; `404`; `409` `itemOfOtherSide` in a category, `itemHasEntries` or `itemHasContract` |
| `PUT /projects/{projectId}/items/{itemId}/table-percentages` with `{ isOn }` | `ManageStructure` | `200`; `404`. Whether the item's reports show each table's percentage (AC-46.9, R37); off until chosen, in the History table |

Every change also answers `409` `projectFinished` in a finished project. `type` is the item's side, `expenses` or `revenue` (FR-38): entering an expense offers the expense items, entering revenue the revenue ones.

## Tables

| Table | Holds |
| --- | --- |
| `categories` | A project's main categories: name, side, place among the lines of its side, whether active |
| `items` | A project's items: name, side, place, whether active, whether its tables' percentages show |
| `item_categories` | The main category an item is in, a row for each item in one; an item with no row stands alone |
| `item_tables` | An item's tables: name, `''` for the item's own; its place among the item's tables. The columns it ticks are rows of `table_columns` ([UC-013](UC-013-item-columns.md)); a contract is a row of `contracts` with its table's id |

## Rules and where they live

The tests are Go's: the structure's in `internal/structure`, those that need entries in `internal/entries/tables_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R14, R20, R34, #196 R7: a project starts with no item, and its approval gives it the five fixed columns alone; nothing is copied | `projects.addWithManager` adds none, `projects.ApproveProject` the fixed columns | `TestR193_R34_R43_R44_ANewProjectHoldsNothingAndATableNeedsColumns`, `TestUC012_R193_R14_R34_R43_AProjectHoldsNoSheetColumnSetOrListFromItsRegistration` |
| #196 R7, R8: a table holds the fixed columns whatever is sent, the four besides the description required; a column the project does not hold is refused `unknownColumn` | `structure.TableColumns` | `StructureTest.aTableHoldsTheFiveFixedColumnsLockedTheFourBesidesTheDescriptionRequiredAndLocked`, `StructureTest.aNewProjectsFirstTableHoldsTheFiveFixedColumnsAlone` |
| #196 G10, G11: a new table ticks what the newest table of its side ticks, a contract what the newest contract ticks | `structure.LastTicked` | `StructureTest.aNewTableIsOfferedTheColumnsOfTheNewestTableOfItsSide` |
| #196 G1: unticking a column whose values entries hold takes them off that table's entries alone, each with its History line | `entries.EditTable` | `StructureTest.untickingAColumnWhoseValuesEntriesHoldAsksFirstThenTakesTheValuesFromThatTableAlone` |
| R18: an item is added to its side, in a category or standing alone, and shows in that side's summary by itself | `structure.AddItem`, `structure.Lines` | `TestR193_R18_ANewItemShowsOnItsSideByItself` |
| R19: a main category is added to a side, renamed, ordered, stopped, and deleted while it holds no item; its line is its items' total | `structure.CreateCategory`, `structure.DeleteCategory` | `TestR193_R19_AMainCategoryIsAddedRenamedAndDeletedWhileItHoldsNoItem` |
| R19: an item moves into or out of a category of its side at any time, and never into one of the other | `structure.MoveItem` | `TestR193_R19_AnItemMovesIntoAndOutOfACategoryOfItsSideAtAnyTime` |
| R21, R24, R30: an item is added with its tables, a contract among them, and a table without a name takes the item's; one that cannot be kept leaves nothing | `contracts.CreateSheet` | `TestR193_R21_R24_R30_AnItemIsAddedWithItsTablesAContractsAmongThemAndATableWithoutANameTakesTheItems`, `TestR193_R21_ATableThatCannotBeKeptLeavesNothingOfItsItem` |
| R22, #196 R3, G16: a table is added, renamed, given other columns and removed while no entry is in it, one removed since among them | `contracts.CreateTable`, `contracts.EditTable`, `contracts.DeleteTable` | `TestR193_R22_R23_G16_ATableIsAddedRenamedGivenOtherColumnsAndRemoved`, `TestD1_R193_G16_ARemovedMovementLeavesItsTablesTotalAndKeepsItsTable` |
| R24, R32, D30: a table becomes a contract, and back, while nothing is recorded in it | `contracts.EditTable` | `TestR193_R24_R32_D30_ATableBecomesAContractAndBackWhileNothingIsRecordedInIt` |
| D29: a contract's table is for whoever keeps the settings | `contracts.mayContract` | `TestR193_D29_AContractsTableIsForWhoeverKeepsTheSettings` |
| R33, R35, G25: «رأس المال» is a sheet as any other of the revenue side, with no contract in it | `contracts.CreateSheet`, `entries.Record` | `TestR193_R33_R35_G25_RasAlMalIsASheetAsAnyOtherOfTheRevenueSide` |
| R33, #101, #184: its tables show in their order to each reader they are ticked for | `entries.ItemTablesOf` | `TestR193_R33_R101_R184_TheTablesOfRasAlMalAreInTheirOrderForWhoeverTheyAreTickedFor` |
| An item's tables, contracts too, reorder as one list, which is the order of its sheet; a new table goes last (AC-46.8) | `structure.ReorderTables`, `structure.NextTable` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes`, `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce`, `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| R10: an expense is offered an item's tables and each active contract, in its sheet's order | `entries.Routes.entryTables`, `entries.offered` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes` |
| R7: no disabled item or category, and no item without a table is offered; revenue items are offered only to whoever moves money (redix-api #101) | `entries.Routes.entryTables` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes` |
| FR-38, R21: an item's side changes while no entry is in it, in the History table, old and new, and it is offered on its new side | `structure.ChangeItemSide` | `TestUC012_FR38_R193_R21_AnItemsSideChangesAndItIsOfferedOnItsNewSide`, `TestUC012_R193_FR38_G16_D30_WhatIsKeptInAnItemsTablesHoldsItsSideAndItsTables`, `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| AC-46.9: whether an item's tables show their percentages is kept with its History line | `structure.SetTablePercentages` | `TestAC46_9_AnItemsChoiceOfItsTablesSharesIsKeptWithItsHistoryLine` |
| An item and its tables are added last and renamed in their place | `structure.AddItem`, `structure.AddTable` | `TestUC012_R193_R30_AnItemAndItsTablesAreAddedLastAndRenamedInTheirPlace` |
| FR-05 as it copied a template, AC-05.2, redix-api #111: **retired** (redix-api #193 R14), nothing is copied; read R43 above | | |
| The item types purchases, contractor payments, both, sale, VAT refund, other revenue and capital (FR-38, UC-068, #109): **retired** 3 Dec 2026 (redix-api #193 R21, R27, R33); read "How it fits together" | | |
| A change in one project touches nothing else (BR-33) | Each project's own rows | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| One project's route never reaches another's rows (BR-33) | `structure.ItemIn`, `structure.changeCategory` | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| The order set here is the order of the report (AC-39.1) | `structure.ReorderLines`, `structure.ReorderItems` | `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce` |
| An order names every row exactly once | `structure.inOrder` | `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce` |
| A disabled item leaves entry and stays listed; no item is ever deleted (AC-05.3, BR-15) | `structure.OfferedOf`; no delete route of an item exists | `TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone`, `TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted` |
| A disabled category takes its items out of entry | `structure.Offers` | `TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone` |
| What was disabled can be enabled | `structure.ActivateItem`, `structure.ActivateCategory` | `TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone` |
| An item is offered only on its side (AC-38.1) | `structure.OfferedOf` | `TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone` |
| A new item reaches Field at their next read (AC-05.1) | `structure.OfferedOf` | `TestAC05_1_AC05_3_AC38_1_EachSideOffersItsActiveItemsAlone` |
| A name has 1 to 100 characters, spaces around it trimmed; a table's may be empty | `naming.Named` | `TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted` |
| Everyone with access reads; only Finance changes | `access.ManageStructure` | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, an endpoint filter | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| R28, R29, R30, R39, R41, R42: the upgrade kept every table and entry where it was, every issued figure and who sees what | `internal/db/migrations/00042_sheet_tables.sql` | `TestR193_R28_R29_R30_R39_R41_R42_TheMigrationKeepsEveryTableAndEntryWhereItWasAndEveryIssuedFigure` |

## On the web: Main categories and Items (redix-api #174, #196)

Setup is three pages of the side menu, for whoever shapes the structure: Main categories, Items and Columns ([UC-013](UC-013-item-columns.md)) (#196 R1). Every add and every edit opens in one popup over the page, never a form in the details panel; the panel shows what was chosen, with its actions (R5, AC-9). Escape closes the popup first, then the panel (R12).

**Main categories** lists each side, the expenses first, in the order of the periodic report: each main category with how many items it holds, and each item standing alone as a line of its own (G12). New main category is at the head, gray in a finished project. A row opens the category in the details panel: Add item in it, Rename, Disable or Enable, and Delete, asked first in the panel and refused while it holds an item (#193 R19). A line moves among its side's by dragging it or with Alt+Up and Alt+Down (#174 D1).

**Items** lists each side's items under their main categories, then those standing alone, each row with its tables as chips, a contract's marked, and New table; a search finds an item by its name or its category's, and says when none matches (R4). New item is at the head. An item moves among its category's by dragging or with Alt and the arrows. A row opens the item in the details panel: its tables in their order, each opening its popup, moved by dragging or with Alt and the arrows; New table; Rename, Change side, Main category, the table percentages ticked, and Disable or Enable.

**The table's popup**, New table and a table's Edit, asks its name, the item's own when left empty (#193 R30); on an expense item, whether it is a contract, and a contract's contractor, searched, whether its value is open, and its value (#193 R24), the tick gray for whoever may not keep the settings (D29); then the project's columns in their one order, each with «في الجدول» and «إلزامي», the five fixed ones ticked and locked, the four besides the description required and locked (R7, R8), and Column missing?, which opens Columns. A new table comes ticked as the newest table of its side, a contract as the newest contract (G10, G11). An Edit unticking a column whose values entries hold says how many first, and is kept on the second Save (G1). Delete is asked first in the popup. Whoever lacks ManageStructure sees none of the pages, and a finished project shows them without handles or actions. Its pages are in `go-backend/web` (`structure.go`, `structure.templ`, `tables.go`, `tables.templ`, the popup in `setup.go` and `setup.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/categories`, `GET /tab/items?text=` | Main categories; Items, searched | `200` the tab's content; out of the menu without ManageStructure |
| `GET /details/structure/category/{id}`, `GET /details/structure/item/{id}` | A category or an item in the details panel; `?asking=delete` for a category's deletion asked first | `200` the panel; `404` without ManageStructure, or for one the project does not hold |
| `GET /popup/structure/category/{id}`, `GET /popup/structure/item/{id}` | New main category and New item (`id` `new`, an item in the category `?category=` names), or `?asking=rename`, an item's `side` or `category` | `200` the popup, drawn again as typed when an item's side changes; `404` as above |
| `POST /structure/category/new/add`, `POST /structure/category/{id}/rename`, `…/disable`, `…/enable`, `…/delete` | Keeps New main category (`name`, `side`) or Rename (`name`), disables, enables or deletes a category | `200`: the popup closed, the page in front and the category's panel drawn again, the page alone once deleted; or the popup or the panel saying why not, as typed; `403` without ManageStructure; `404` for an action there is none of |
| `POST /structure/item/new/add`, `POST /structure/item/{id}/rename`, `…/side`, `…/category`, `…/percentages`, `…/disable`, `…/enable` | Keeps New item (`name`, `side`, `category`) or an item's Rename, Change side, Main category, table percentages (`held` while ticked), Disable or Enable | as above |
| `GET /popup/table/{item}/{id}` | New table (`id` `new`) or a table's Edit, drawn again as typed when its contract tick or its contractor's search changes; `?asking=delete`, its deletion asked first | `200` the popup; `404` without ManageStructure, or for an item or a table there is none of |
| `POST /table/{item}/new/add`, `…/{id}/edit`, `…/{id}/delete` | Keeps New table or an Edit (`name`, `column` and `required` for each ticked, a contract's fields, `confirmed` once its warning was shown), or deletes a table | `200`: the popup closed, the page in front and the item's panel drawn again; or the popup saying why not or what an Edit takes, as typed; `403`; `404` as above |
| `POST /structure/reorder`, `POST /structure/category/{id}/reorder`, `POST /table/{item}/reorder` | Keeps the order of one side's lines, of a category's items, or of an item's tables (`ids`, comma-separated) | `200` the page, saying why above the rows when refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R1, R5: New main category, New item in it and Rename open in the popup, each closing once kept; the panel shows what was kept | `web.site.keepStructure`, `web.site.drawKept` | `StructureTest.newMainCategoryNewItemInItAndRenameWorkInThePopupWhichEachCloses` |
| R12: Escape closes the popup and leaves the panel, then closes the panel | `web.popup` | `StructureTest.escapeClosesThePopupAndLeavesTheDetailsPanelThenClosesThePanel` |
| #193 R18, R19, G12: an item stands alone under its side, a line of its own on Main categories, until it is moved to a main category, and out again | `structure.MoveItem`, `web.structureShown` | `StructureTest.anItemStandsAloneUnderItsSideALineOfItsOwnOnMainCategoriesUntilItIsMovedToAMainCategoryAndOutAgain` |
| #193 R19: a main category is deleted, asked first, only while it is empty; an item added in a revenue category takes its side | `structure.DeleteCategory`, `structure.AddItem` | `StructureTest.aMainCategoryIsDeletedAskedFirstOnlyWhileItIsEmpty`, `StructureTest.anItemAddedInARevenueCategoryTakesItsSide` |
| R4: the search finds an item by its name or its main category's, and says when none matches | `web.structureShown.items` | `StructureTest.theSearchFindsAnItemByItsNameOrItsMainCategorysAndSaysWhenNoneMatches` |
| #174 D1, AC-39.1: an item or a table dragged, or moved with Alt and the arrows, keeps its new place | `structure.ReorderItems`, `structure.ReorderTables`, `web.reorderRows` | `StructureTest.anItemMovedWithAltDownOrDraggedKeepsItsNewPlace`, `StructureTest.aTableDraggedKeepsItsNewPlace` |
| R3, R5: New table, a table's Edit, a table moved with Alt+Up, and Delete asked first, from an item's panel; Cancel keeps it; an item added with no table takes one from its row | `contracts.CreateTable`, `entries.EditTable`, `contracts.DeleteTable` | `StructureTest.newTableATablesEditATableMovedWithAltUpAndDeleteAskedFirstFromAnItemsPanel`, `StructureTest.cancelKeepsATableWhoseDeletionWasAsked`, `StructureTest.anItemIsAddedWithNoTableAndOneIsAddedToItAfterFromItsRow` |
| R7, R8: the popup holds the five fixed columns ticked and locked, the four besides the description required and locked; a new project's first table holds them alone; Column missing? opens Columns | `web.tickRow`, `structure.TableColumns` | `StructureTest.aTableHoldsTheFiveFixedColumnsLockedTheFourBesidesTheDescriptionRequiredAndLocked`, `StructureTest.aNewProjectsFirstTableHoldsTheFiveFixedColumnsAlone`, `StructureTest.columnMissingOpensColumnsAndClosesThePopup` |
| G10, G11: a new table comes ticked as the newest table of its side | `structure.LastTicked` | `StructureTest.aNewTableIsOfferedTheColumnsOfTheNewestTableOfItsSide` |
| G1: an Edit unticking a column whose values entries hold asks first, and a fact unticked warns of nothing | `web.untickWarnings`, `entries.EditTable` | `StructureTest.untickingAColumnWhoseValuesEntriesHoldAsksFirstThenTakesTheValuesFromThatTableAlone` |
| #193 R22, R30: a table without a name shows its item's; a second one, or one named as another table, is refused with its words; a name is shown as typed; every name holds the API's longest | `contracts.CreateTable`, `naming.Named` | `StructureTest.aTableWithoutANameShowsTheNameOfItsItemWhateverTheItemIsCalled`, `StructureTest.aSecondTableWithoutANameOrNamedAsTheItemIsRefused`, `StructureTest.aTableRenamedToTheNameOfAnotherKeepsItsOwn`, `StructureTest.aTableNameWithSignsIsShownAsItWasTyped`, `StructureTest.everyNameInTheStructureIsRequiredAndHoldsTheApisLongestName` |
| G16, #76 row 453: a table holding entries, one waiting for approval, or one removed after its approval is not deleted and does not become a contract | `contracts.DeleteTable`, `contracts.EditTable` | `StructureTest.aTableHoldingEntriesIsNotDeletedAndDoesNotBecomeAContract`, `StructureTest.aTableWithAnEntryWaitingForApprovalIsNotDeleted`, `StructureTest.aTableWhoseEntryWasRemovedAfterItsApprovalIsNotDeletedAndTheMessageSaysWhy` |
| FR-38, #193 R21, R24: an item's side changes while nothing is entered in it and it holds no contract | `structure.ChangeItemSide` | `StructureTest.anItemsSideChangesWhileNothingIsEnteredInIt`, `StructureTest.anItemHoldingEntriesOrOneRemovedAfterItsApprovalDoesNotChangeItsSide`, `StructureTest.anItemHoldingAContractDoesNotChangeItsSide` |
| #193 R24, R32, D30: New table makes a contract, of a value above zero or open, with its contractor searched; an empty table becomes a contract and a table again; a revenue item's table is never one | `contracts.CreateTable`, `contracts.EditTable` | `StructureTest.newTableTickedAContractAsksItsContractorAndItsValue`, `StructureTest.newTableMakesAContractWhichSaysWhatRemainsOfIt`, `StructureTest.aContractOfOpenValueAsksNoValueAndSaysWhatItIs`, `StructureTest.aContractTakesAValueAboveZeroWithTwoDecimalsAtMost`, `StructureTest.aContractWithNoContractorIsRefusedWithItsWords`, `StructureTest.aContractWithNoContractorOrNoValueIsRefusedWithItsWordsAndWhatWasTypedStays`, `StructureTest.theSearchOfTheContractorsNarrowsThem`, `StructureTest.anEmptyTableBecomesAContractAndATableAgain`, `StructureTest.aRevenueItemsTableIsNeverAContract` |
| D29: whoever may not keep the settings adds no contract and changes none | `web.mayKeepTable`, `contracts.mayContract` | `StructureTest.whoeverMayNotKeepTheSettingsAddsNoContractAndChangesNone` |
| AC-04.1: a finished project keeps its categories, items and tables as they are | `web.page.mayShape` | `StructureTest.aFinishedProjectKeepsItsCategoriesItemsAndTablesAsTheyAre` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The item picker on the entry screens | The entry use cases, through `GET .../categories/offered` |
| Printing in the order set here (AC-39.1) | The periodic report, which reads `SortOrder` |
