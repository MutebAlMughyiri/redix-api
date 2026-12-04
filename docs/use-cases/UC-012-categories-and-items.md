[Documentation](../README.md) › UC-012

# UC-012: Manage categories, items and their tables

**What it is for:** shaping a project's two sides, expenses and revenue (FR-05, FR-38, FR-39): its main categories, its items - the sheets of the report - and their tables, which entries are recorded in and the summary and the periodic report print, in this order. What a table asks comes from the column set it points at ([UC-013](UC-013-item-columns.md)).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads it.
**Issue:** redix-api #30 and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the app side is redix-app #31.

## How it fits together

**A sheet holds tables. A table has a name and its columns. Nothing else decides what can be recorded in it** (redix-api #193, the owner, 3 Dec 2026).

| Part | What it is |
| --- | --- |
| A side | Expenses or revenue. A main category is of one side, chosen as it is made, and never changes; an item is on one side, changed only while no entry is in it (R18, R19, R21) |
| A main category | A named line of its side, holding items of that side. Its line in the summary is the total of its items, which are not listed under it (R19, R25) |
| An item | A sheet: in a main category of its side, or standing alone, where it is a line of its own (R18). It moves in or out at any time. It is added with its tables, or with none (R21, G13) |
| A table | One of an item's, with a name and a column set of its own (R22, R23). One without a name shows its item's (R30). An entry is in one table, so a table holding any is never deleted (G16) |
| A contract | A table of an expense item ticked «عقد», which names its contractor and its value too ([UC-020](UC-020-contracts.md), R24). The tick turns a table into a contract, and back, while no entry is in it (D30). It stands gray for whoever lacks `ManageSettings` (D29) |
| A line | What the summary, the reports, Add entry and the permission ticks list: a main category with its items, or an item standing alone |

«رأس المال» is a revenue item as any other, its tables the people whose money it is: money coming in adds to a table, and «سحب مبلغ» takes out of it (R33, R36, R47). A new project holds no item, no column set and no list (R34, R43): everything is added by hand, or imported from another project's file ([UC-071](UC-071-load-a-project-file.md)). An item added shows on its side of the summary from then on, by itself. Wherever a table is asked its columns, whoever shapes the structure makes a new set right there, named after the table or the item, and fills it on its columns page; the form stays as it was typed, with the new set chosen (R45, R46, R57, R58, [UC-013](UC-013-item-columns.md)).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/categories` | `ReadProject` | `200` every line, disabled ones included, the expenses first and each side in the order of the report: `{ id, name, isRevenue, isActive, standsAlone, items: [{ id, name, type, isActive, tables: [{ id, name, kind, setId }], showsTablePercentages }] }` |
| `GET /projects/{projectId}/categories/offered?itemType=` | `ReadProject` | `200` the lines an entry of that side may choose from; `400` for another word. The entry use cases call it |
| `POST /projects/{projectId}/categories` with `{ name, isRevenue }` | `ManageStructure` | `201` the category, at the end of its side; `400` `invalidName` |
| `POST /projects/{projectId}/categories/reorder` with `{ ids }`, every line of one side | `ManageStructure` | `200`; `400` `invalidOrder` |
| `PUT /projects/{projectId}/categories/{categoryId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `DELETE /projects/{projectId}/categories/{categoryId}` | `ManageStructure` | `200`; `404`; `409` `categoryHasItems` while it holds an item |
| `POST /projects/{projectId}/items` with `{ name, type, categoryId, tables: [{ name, setId, isContract, supplierId, value, isOpenValue }] }`, no `categoryId` for one standing alone | `ManageStructure`, and `ManageSettings` for a contract among them | `201` the item with its tables, at the end, all of it or nothing (R21); `400` `invalidName`, `setNeeded` for a table without columns (R44), or a contract's refusals; `403` a contract without `ManageSettings`; `404` for a category or a set the project does not hold; `409` `itemOfOtherSide` or `tableNameTaken` |
| `PUT /projects/{projectId}/items/{itemId}/category` with `{ categoryId }`, none to stand alone | `ManageStructure` | `200`; `404`; `409` `itemOfOtherSide` |
| `POST /projects/{projectId}/categories/{categoryId}/items/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/items/{itemId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/items/{itemId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `GET /projects/{projectId}/items/{itemId}/tables` | `ReadProject` | `200` the item's tables the caller may see, in the order its sheet prints them: `{ id, name, kind, setId, count, contract }`, `kind` `table` or `contract`, `count` how many approved entries it holds; `404` |
| `POST /projects/{projectId}/items/{itemId}/tables` with a table as above | `ManageStructure`, and `ManageSettings` for a contract | `201` its id, the table last; `400` `invalidName`, `setNeeded`, or a contract's refusals; `403`; `404` for an item or a set; `409` `tableNameTaken` |
| `PUT /projects/{projectId}/items/{itemId}/tables/{tableId}` with a table as above | The same | `200`, its name and columns as typed, and ticked a contract its contractor and value; `400` `setNeeded`; `409` `tableHasEntries` for a tick put on or taken off while an entry is in it (D30) |
| `DELETE /projects/{projectId}/items/{itemId}/tables/{tableId}` | The same | `200`; `404`; `409` `tableHasEntries`, an entry removed since among them (G16) |
| `POST /projects/{projectId}/items/{itemId}/tables/{tableId}/own-columns` | `ManageStructure` | `200`, the table pointing at a copy of its set under its own name (AC-41.3); `404` |
| `POST /projects/{projectId}/items/{itemId}/tables/reorder` with `{ ids }`, every table of the item | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `GET /projects/{projectId}/entry-tables` | `ReadProject` | `200` every table an entry may go into (redix-app #84): each active line's items with a table to offer, `{ id, name, standsAlone, items: [{ id, name, isRevenue, tables: [{ id, kind, name, setId, columnKeys }] }] }`, each item's tables in its sheet's order: the tables of expenses and the active contracts to whoever records entries, the tables of revenue to whoever moves money, and none the caller does not see |
| `PUT /projects/{projectId}/items/{itemId}/side` with `{ type }` | `ManageStructure` | `200`; `404`; `409` `itemOfOtherSide` in a category, `itemHasEntries` or `itemHasContract` |
| `PUT /projects/{projectId}/items/{itemId}/table-percentages` with `{ isOn }` | `ManageStructure` | `200`; `404`. Whether the item's reports show each table's percentage (AC-46.9, R37); off until chosen, in the History table |

Every change also answers `409` `projectFinished` in a finished project. `type` is the item's side, `expenses` or `revenue` (FR-38): entering an expense offers the expense items, entering revenue the revenue ones.

## Tables

| Table | Holds |
| --- | --- |
| `categories` | A project's main categories: name, side, place among the lines of its side, whether active |
| `items` | A project's items: name, side, place, whether active, whether its tables' percentages show |
| `item_categories` | The main category an item is in, a row for each item in one; an item with no row stands alone |
| `item_tables` | An item's tables: name, `''` for the item's own; the column set it points at; its place among the item's tables. A contract is a row of `contracts` with its table's id |

## Rules and where they live

The tests are Go's: the structure's in `internal/structure`, those that need entries in `internal/entries/tables_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R14, R20, R34, R43: a project starts with no item, no column set and no list; nothing is copied and none is written in the code | `projects.addWithManager` adds none | `TestR193_R34_R43_R44_ANewProjectHoldsNothingAndATableNeedsColumns`, `TestUC012_R193_R14_R34_R43_AProjectHoldsNoSheetColumnSetOrListFromItsRegistration` |
| R44: a table, named or a contract, typed without a column set is refused `setNeeded` | `structure.refuseSet` | `TestR193_R34_R43_R44_ANewProjectHoldsNothingAndATableNeedsColumns`, `TestWeb_R193_R43_R44_ATableIsRefusedWhileTheProjectHasNoColumnSet` |
| R18: an item is added to its side, in a category or standing alone, and shows in that side's summary by itself | `structure.AddItem`, `structure.Lines` | `TestR193_R18_ANewItemShowsOnItsSideByItself` |
| R19: a main category is added to a side, renamed, ordered, stopped, and deleted while it holds no item; its line is its items' total | `structure.CreateCategory`, `structure.DeleteCategory` | `TestR193_R19_AMainCategoryIsAddedRenamedAndDeletedWhileItHoldsNoItem` |
| R19: an item moves into or out of a category of its side at any time, and never into one of the other | `structure.MoveItem` | `TestR193_R19_AnItemMovesIntoAndOutOfACategoryOfItsSideAtAnyTime` |
| R21, R24, R30: an item is added with its tables, a contract among them, and a table without a name takes the item's; one that cannot be kept leaves nothing | `contracts.CreateSheet` | `TestR193_R21_R24_R30_AnItemIsAddedWithItsTablesAContractsAmongThemAndATableWithoutANameTakesTheItems`, `TestR193_R21_ATableThatCannotBeKeptLeavesNothingOfItsItem` |
| R22, R23, G16: a table is added, renamed, given other columns and removed while no entry is in it, one removed since among them | `contracts.CreateTable`, `contracts.EditTable`, `contracts.DeleteTable` | `TestR193_R22_R23_G16_ATableIsAddedRenamedGivenOtherColumnsAndRemoved`, `TestD1_R193_G16_ARemovedMovementLeavesItsTablesTotalAndKeepsItsTable` |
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

## On the web: Categories and items (redix-api #174)

The web's Categories and items is the app's screen in the shell, its item in the side menu for whoever shapes the structure: New category and Add item, gray in a finished project; the hint that dragging sets the order of the periodic report; a search finding a line by its name or an item's; then each side, the expenses first, with its main categories and the items standing alone, from `structure.ListOf`, the function `GET /projects/{id}/categories` answers. A row opens in the details panel with what the app's card and row menu offer: a category's Add item, Rename, Disable or Enable, and Delete asked first; an item's Rename, Tables, Change side, Main category, the table percentages ticked, and Disable or Enable. Add item asks the name, the side - the category's when it is added in one - and its tables, each with its name, its columns, the set used last chosen first (D25), and on the expense side a «عقد» tick that asks the contractor and the value (R24). Each keeps through the rule the app's route runs. A line moves among its side's, an item among its category's, by dragging it or with Alt+Up and Alt+Down (D1). Whoever lacks ManageStructure sees no such item, and a finished project shows it without handles or actions. Its pages are in `go-backend/web` (`structure.go`, `structure.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/categories?text=` | Categories and items, searched | `200` the tab's content; the item stays out of the menu without ManageStructure |
| `GET /details/structure/category/{id}`, `GET /details/structure/item/{id}` | A category or an item in the details panel; `?asking=rename`, a category's `item` (Add item) or `delete`, an item's `side` or `category` | `200` the panel or its form; `404` without ManageStructure, or for one the project does not hold |
| `GET /details/structure/category/new`, `GET /details/structure/item/new` | New category's form, and Add item's for an item standing alone; a table added or taken out and a tick draw it again, as typed | `200` the form |
| `POST /structure/category/new/add`, `POST /structure/category/{id}/rename`, `…/disable`, `…/enable`, `…/delete` | Keeps New category (`name`, `side`) or Rename (`name`), disables, enables or deletes a category | `200` the category in the panel, Categories and items beside it; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /structure/item/new/add`, `POST /structure/item/{id}/rename`, `…/side`, `…/category`, `…/percentages`, `…/disable`, `…/enable` | Keeps Add item (`name`, `side`, `category` and each table's fields) or an item's Rename, Change side, Main category, table percentages (`held` while ticked), Disable or Enable | as above |
| `GET /tab/itemTables?item={id}&text=` | An item's Tables, searched | `200` the tab's content; its title only for an item the project does not hold |
| `GET /details/tables/{item}/{id}` | A table in the details panel; `?asking=edit` or `delete`; `id` `new` for Add table | `200` the panel or its form; `404` without ManageStructure, or for an item or a table there is none of |
| `POST /tables/{item}/new/add`, `…/{id}/edit`, `…/{id}/delete`, `…/{id}/own` | Keeps Add table or Edit, deletes a table, or gives it its own columns | `200` the table in the panel, Tables beside it, or Tables alone once deleted; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /tables/{item}/reorder` | Keeps the tables' order (`ids`, comma-separated) | `200` Tables, saying why above it when refused |
| `POST /structure/reorder`, `POST /structure/category/{id}/reorder` | Keeps the order of one side's lines, or of a category's items (`ids`, comma-separated) | `200` Categories and items, saying why above it when refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Categories and items lists every category with its items in the report's order, how many it holds or that it is disabled, each item's tables; the search finds a line by its name or an item's | `structure.ListOf`, `web.structureShown` | `TestWeb_R174_UC012_CategoriesAndItemsListAsTheAppsScreen` |
| R18, R19: each side shows its main categories and the items standing alone | `structure.ListOf`, `web.structureShown` | `TestWeb_R193_R18_R19_EachSideShowsItsMainCategoriesAndTheItemsStandingAlone` |
| R19: a main category is made on its side, filled, emptied and deleted | `structure.CreateCategory`, `MoveItem`, `DeleteCategory` | `TestWeb_R193_R19_AMainCategoryIsMadeFilledEmptiedAndDeleted` |
| R21, R24, R30: Add item asks its name, its side and its tables, a contract among them | `contracts.CreateSheet`, `web.drawNewItem` | `TestWeb_R193_R21_R24_R30_AnItemIsAddedWithItsTablesAContractsAmongThem` |
| D29: the «عقد» tick is gray for whoever may not keep the settings | `web.tableFormOf` | `TestWeb_R193_D29_AContractsTickIsGrayForWhoeverMayNotKeepTheSettings` |
| New category, Rename, Disable and Enable, Add item with its side, an item's Rename, Change side, table percentages, Disable and Enable, as the app's dialogs and menus: a name of 1 to 100 letters, no change of side for an item with entries | `structure.CreateCategory`, `RenameCategory`, `ActivateCategory`, `contracts.CreateSheet`, `structure.RenameItem`, `ChangeItemSide`, `SetTablePercentages`, `ActivateItem` | `TestWeb_R174_UC012_CategoriesAndItemsChangeAsTheAppsDialogs` |
| A row moves among its own and the order is kept, as the periodic report's; an order that is not exactly the list's is refused (AC-39.1, D1) | `structure.ReorderLines`, `structure.ReorderItems`, `web.reorderRows` | `TestWeb_R174_D1_ARowMovesAmongItsOwnAndTheOrderIsKept` |
| Tables lists an item's tables in its sheet's order with their kind and approved entries, searched by name | `entries.ItemTablesOf`, `web.tablesShown` | `TestWeb_R174_UC012_TablesListAsTheAppsScreen` |
| R22, R23, R24: Add table, Edit and Delete asked first as the app's, a table's own columns, the order kept, refused when it is not exactly the item's tables (AC-46.8) | `contracts.CreateTable`, `EditTable`, `DeleteTable`, `structure.GiveOwnColumns`, `ReorderTables` | `TestWeb_R193_R22_R23_R24_ATableIsAddedChangedMovedAndRemovedAsTheAppsDialogs` |
| A contract's table is named after its contractor, its contract's figures beside it | `entries.ItemTablesOf` | `TestWeb_R174_UC012_TablesNameAContractAsTheApps` |
| Tables are for whoever shapes the structure; a finished project changes nothing; a failing database answers 500 | `web.site.keepTable`, `web.site.reorderTables` | `TestWeb_R174_UC012_TablesAreForWhoeverShapesTheStructure` |
| A tab opened for one record - a person's Permissions, a set's Columns, a list's choices or an item's Tables - shows it again when its title is pressed or the page opens anew; a side menu's tab opens fresh | `web.recordTabs`, `web.view.recordOf` | `TestWeb_R174_ATabOpenedForOneRecordShowsItAgain` |
| Categories and items is for whoever shapes the structure; a finished project shows it without handles or actions and changes nothing (AC-04.1); a failing database answers 500 | `web.page.mayShape`, `web.site.keepStructure` | `TestWeb_R174_StructureIsForWhoeverShapesItAndAFinishedProjectChangesNothing` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The item picker on the entry screens | The entry use cases, through `GET .../categories/offered` |
| Printing in the order set here (AC-39.1) | The periodic report, which reads `SortOrder` |
