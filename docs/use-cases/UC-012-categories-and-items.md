[Documentation](../README.md) › UC-012

# UC-012: Manage categories and items

**What it is for:** shaping a project's two sides, expenses and revenue (FR-05, FR-38, FR-39): its main categories, its items and their sub-tables, which entries are recorded against and the summary and the periodic report print, in this order. What an item asks comes from the column set it points at ([UC-013](UC-013-item-columns.md)).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads it.
**Issue:** redix-api #30 and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the app side is redix-app #31.

## How it fits together

| Part | What it is |
| --- | --- |
| A side | Expenses or revenue. An item is of the side its type says; a main category is of one side, chosen as it is made, and never changes (R18, R19) |
| A main category | A named line of its side, holding items of that side. Its line in the summary is the total of its items (R19) |
| An item | In a main category of its side, or standing alone, where it is a line of its own (R18). It moves in or out at any time |
| A line | What the summary, the reports, Add entry and the permission ticks list: a main category with its items, or an item standing alone |

A new project starts with رأس المال alone, a revenue item standing by itself, with the list and the column set it needs (R12): the project is ready as it is made. Every other category, item, set and list is added by hand, or imported from another project's file ([UC-071](UC-071-load-a-project-file.md)). An item added shows on its side of the summary from then on, by itself.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/categories` | `ReadProject` | `200` every line, disabled ones included, the expenses first and each side in the order of the report: `{ id, name, isRevenue, isActive, standsAlone, items: [{ id, name, type, isActive, showsTablePercentages, setId, contractsSetId, subgroups }] }` |
| `GET /projects/{projectId}/categories/offered?itemType=` | `ReadProject` | `200` the lines an entry of that type may choose from; `400` for another word. The entry use cases call it |
| `POST /projects/{projectId}/categories` with `{ name, isRevenue }` | `ManageStructure` | `201` the category, at the end of its side; `400` `invalidName` |
| `POST /projects/{projectId}/categories/reorder` with `{ ids }`, every line of one side | `ManageStructure` | `200`; `400` `invalidOrder` |
| `PUT /projects/{projectId}/categories/{categoryId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `DELETE /projects/{projectId}/categories/{categoryId}` | `ManageStructure` | `200`; `404`; `409` `categoryHasItems` while it holds an item |
| `POST /projects/{projectId}/items` with `{ name, type, categoryId, setId, contractsSetId }`, no `categoryId` for one standing alone | `ManageStructure` | `201` the item, at the end, with its general group and the sets its type needs; `400` `invalidName`; `404` for a category or a set it needs that the project does not hold; `409` `itemOfOtherSide` or `capitalItemExists` |
| `PUT /projects/{projectId}/items/{itemId}/category` with `{ categoryId }`, none to stand alone | `ManageStructure` | `200`; `404`; `409` `itemOfOtherSide` |
| `POST /projects/{projectId}/categories/{categoryId}/items/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/items/{itemId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/items/{itemId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `POST /projects/{projectId}/items/{itemId}/subgroups` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName` or `itemTakesNoPurchases`; `404` |
| `PUT /projects/{projectId}/items/{itemId}/subgroups/{subgroupId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `generalSubgroup` |
| `GET /projects/{projectId}/items/{itemId}/tables` | `ReadProject` | `200` the item's tables in the order its sheet prints them: its general table (named after the item), each named subgroup, each contract's payments (named after its contractor), with how many approved entries each holds; `404` |
| `POST /projects/{projectId}/items/{itemId}/tables/reorder` with `{ ids }`, every subgroup and contract of the item | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `GET /projects/{projectId}/entry-tables` | `ReadProject` | `200` every table an entry may go into (redix-app #84): each active line's items with a table to offer, `{ id, name, items: [{ id, name, type, tables: [{ id, kind, name, columns }] }] }`, each item's tables in its sheet's order with the columns an entry of each is asked. An item's general and named tables show when it takes purchases, its active contracts when it takes contractor payments, and the revenue items to whoever moves money |
| `DELETE /projects/{projectId}/items/{itemId}/subgroups/{subgroupId}` | `ManageStructure` | `200`; `404`; `409` `generalSubgroup` or `subgroupInUse` |
| `PUT /projects/{projectId}/items/{itemId}/type` with `{ type, setId, contractsSetId }` | `ManageStructure` | `200`, the item keeping its sets and taking those given for what its new type needs; `404`, also for a set needed and not given; `409` `itemOfOtherSide`, `itemHasEntries` or `itemHasContract`, except an item of purchases or of contractor payments becoming both, which every entry and contract stays valid for |
| `PUT /projects/{projectId}/items/{itemId}/table-percentages` with `{ isOn }` | `ManageStructure` | `200`; `404`. Whether the item's sheet in the periodic report calculates each table's percentage (AC-46.9); off until chosen, in the History table |

Every change also answers `409` `projectFinished` in a finished project. `type` is an expense type, `purchases`, `contractorPayments` or `both`, or a revenue type, `sale`, `vatRefund` or `otherRevenue` (UC-068, FR-38): the type says the item's side. Entering an expense offers the items of its type or of both; entering revenue of any kind offers every revenue item. An item's type changes only while no entry names it, and across sides only while it stands alone.

## Tables

| Table | Holds |
| --- | --- |
| `categories` | A project's main categories: name, side, place among the lines of its side, whether active |
| `items` | A project's items: name, type, place, whether active |
| `item_categories` | The main category an item is in, a row for each item in one; an item with no row stands alone |
| `subgroups` | An item's groups, a general one named `''` in each, so an entry always has a subgroup and reports never special-case it; its place among the item's tables |
| `contracts.sort_order` | A contract's place among its item's tables, in the same order as the item's subgroups |

## Rules and where they live

The tests are Go's: the structure's in `internal/structure`, those that need entries in `internal/entries/tables_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| An item a contract names keeps its type, or that contract's payments would be refused | `structure.ChangeItemType` | `TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup` |
| redix-api #109: رأس المال (`ItemType.Capital`) is a revenue type whose tables are its partners: an item with partners keeps its type (`409` `itemHasPartners`), and it takes no sub-table (`itemTakesNoPurchases`) | `structure.ChangeItemType`, `structure.AddSubgroup`, `structure.ItemType.hasSubgroupTables` | `TestR109_R101_R184_PartnersAreTheTablesOfRasAlMalInTheirOrderForWhoeverTheyAreTickedFor` |
| R12, R14, R20: a project holds رأس المال alone from the moment it is registered, standing by itself on the revenue side, calculating each partner's share, with a list and a column set of its own; nothing is copied and nothing else is written in the code | `structure.Start` | `TestR193_R12_R20_ANewProjectHoldsItsCapitalAloneWithAListAndASetOfItsOwn`, `TestUC012_R193_R12_R14_AProjectHoldsItsCapitalItemAloneFromItsRegistration` |
| R18: an item is added to its side, in a category or standing alone, and shows in that side's summary by itself | `structure.AddItem`, `structure.Lines` | `TestR193_R18_ANewItemShowsOnItsSideByItself` |
| R19: a main category is added to a side, renamed, ordered, stopped, and deleted while it holds no item; its line is its items' total | `structure.CreateCategory`, `structure.DeleteCategory` | `TestR193_R19_AMainCategoryIsAddedRenamedAndDeletedWhileItHoldsNoItem` |
| R19: an item moves into or out of a category of its side at any time, and never into one of the other | `structure.MoveItem` | `TestR193_R19_AnItemMovesIntoAndOutOfACategoryOfItsSideAtAnyTime` |
| BR-31, redix-api #109: a project has one رأس المال; a second capital item, added or by a type change, answers `409` `capitalItemExists`, since its total would show one partner's balance to every reader | `structure.change.refuseASecondCapital` | `TestOwner7Nov_BR31_R109_AnItemWithNoPurchasesHasNoSubTableAndAProjectHasOneRasAlMal` |
| BR-31, redix-api #109: رأس المال's tables show every partner to each reader they are ticked for (redix-api #184) | `entries.Routes.itemTables`, `PartnerSight` | `TestR109_R101_R184_PartnersAreTheTablesOfRasAlMalInTheirOrderForWhoeverTheyAreTickedFor` |
| redix-api #109: revenue goes into every revenue item but رأس المال, and a capital item is offered only for a partner | `structure.ItemType.OfferedFor` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| A subgroup no entry uses is removed, and one added later still goes last; the general one is never removed | `structure.DeleteSubgroup`, `structure.AddSubgroup` | `TestUC012_AnItemAndAGroupAreAddedLastAndRenamedInTheirPlace`, `TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup` |
| An item's tables, its general one, its subgroups and its contracts, reorder as one list, which is the order of its sheet; a new subgroup or contract goes last (AC-46.8) | `structure.ReorderTables`, `structure.NextTablePlace` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes`, `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce`, `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| A sub-table holds purchases, so an item that takes none has no sub-table (the owner, 7 Nov 2026) | `structure.CreateSubgroup` | `TestOwner7Nov_BR31_R109_AnItemWithNoPurchasesHasNoSubTableAndAProjectHasOneRasAlMal` |
| A sub-table added is offered to an expense and takes a purchase | `entries.Routes.entryTables`, `entries.Record` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes` |
| An item of purchases or of contractor payments may become both whatever it holds | `structure.ChangeItemType` | `TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup` |
| R10: an expense is offered an item's general table, each named one and each active contract, in its sheet's order | `entries.Routes.entryTables`, `entries.offered` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes` |
| R7: no disabled item or category, and no item without a table is offered; revenue items are offered only to whoever moves money (redix-api #101) | `entries.Routes.entryTables` | `TestAC46_8_R10_R7_AnItemsTablesAreOneOrderedListAndAnExpenseIsOfferedTheActiveOnes` |
| An item's type changes while no entry names it, in the History table, old and new | `structure.ChangeItemType` | `TestUC012_FR38_AnItemsTypeChangesAndItIsOfferedAsItsNewTypeIs`, `TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup`, `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| FR-38: an item is added on its side, and revenue entry offers every revenue item and no expense one | `structure.ItemType.OfferedFor` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| Every item has a general subgroup | `structure.AddItem` | `TestUC012_AnItemAndAGroupAreAddedLastAndRenamedInTheirPlace` |
| FR-05 as it copied a template, AC-05.2, redix-api #111: **retired** (redix-api #193 R12, R14), nothing is copied; read R12 above | | |
| A change in one project touches nothing else (BR-33) | Each project's own rows | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| One project's route never reaches another's rows (BR-33) | `structure.itemIn`, `structure.changeCategory` | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| The order set here is the order of the report (AC-39.1) | `structure.ReorderLines`, `structure.ReorderItems` | `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce` |
| An order names every row exactly once | `structure.inOrder` | `TestAC39_1_AC46_8_TheOrderSetIsTheReportsAndNamesEveryRowExactlyOnce` |
| A disabled item leaves entry and stays listed; no item is ever deleted (AC-05.3, BR-15) | `structure.ItemType.OfferedFor`; no delete route of an item exists | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone`, `TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted` |
| A disabled category takes its items out of entry | `structure.Offers` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| What was disabled can be enabled | `structure.ActivateItem`, `structure.ActivateCategory` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| An item is offered only for what its type allows (AC-38.1) | `structure.ItemType.OfferedFor` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| A new item reaches Field at their next read (AC-05.1) | `structure.OfferedOf` | `TestAC05_1_AC05_3_AC38_1_EntryOffersTheActiveItemsOfItsTypeAlone` |
| A name has 1 to 100 characters, spaces around it trimmed | `naming.Named` | `TestUC012_BR15_ANameHasAtMost100CharactersAndNoItemIsDeleted` |
| The general subgroup has no name to change | `structure.RenameSubgroup` | `TestUC012_AnItemAndAGroupAreAddedLastAndRenamedInTheirPlace` |
| Everyone with access reads; only Finance changes | `access.ManageStructure` | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, an endpoint filter | `TestBR33_AC03_1_AC04_1_WhoReadsAndChangesTheStructureOfTheirProjectAlone` |
| A subgroup an expense or revenue is kept on is not removed (`subgroupInUse`); "is anything kept on it" has one owner for items and subgroups | `structure.DeleteSubgroup` | `TestUC012_WhatIsKeptOnAnItemOrAGroupHoldsItsTypeAndTheGroup` |

## On the web: Categories and items (redix-api #174)

The web's Categories and items is the app's screen in the shell, its item in the side menu for whoever shapes the structure: New category and Add item, gray in a finished project; the hint that dragging sets the order of the periodic report; a search finding a line by its name or an item's; then each side, the expenses first, with its main categories and the items standing alone, from `structure.ListOf`, the function `GET /projects/{id}/categories` answers. A row opens in the details panel with what the app's card and row menu offer: a category's Add item, Rename, Disable or Enable, and Delete asked first; an item's Rename, Tables, Change type, Main category, Column sets, its own columns, the table percentages ticked, and Disable or Enable. Add item asks the name, the type - of the category's side when it is added in one - and the column sets the type needs, those the newest item of that type uses chosen first, and chosen again when the type changes (G11). Each keeps through the rule the app's route runs. A line moves among its side's, an item among its category's, by dragging it or with Alt+Up and Alt+Down (D1). Whoever lacks ManageStructure sees no such item, and a finished project shows it without handles or actions. Its pages are in `go-backend/web` (`structure.go`, `structure.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/categories?text=` | Categories and items, searched | `200` the tab's content; the item stays out of the menu without ManageStructure |
| `GET /details/structure/category/{id}`, `GET /details/structure/item/{id}` | A category or an item in the details panel; `?asking=rename`, a category's `item` (Add item) or `delete`, an item's `type`, `category` or `sets` | `200` the panel or its form; `404` without ManageStructure, or for one the project does not hold |
| `GET /details/structure/category/new`, `GET /details/structure/item/new` | New category's form, and Add item's for an item standing alone | `200` the form |
| `POST /structure/category/new/add`, `POST /structure/category/{id}/rename`, `…/disable`, `…/enable`, `…/delete` | Keeps New category (`name`, `side`) or Rename (`name`), disables, enables or deletes a category | `200` the category in the panel, Categories and items beside it; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /structure/item/new/add`, `POST /structure/item/{id}/rename`, `…/type`, `…/category`, `…/sets`, `…/ownColumns`, `…/percentages`, `…/disable`, `…/enable` | Keeps Add item (`name`, `type`, `category`, `set`, `contractsSet`) or an item's Rename, Change type, Main category, Column sets, its own columns, table percentages (`held` while ticked), Disable or Enable | as above |
| `GET /tab/itemTables?item={id}&text=` | An item's Tables, searched | `200` the tab's content; its title only for an item the project does not hold |
| `GET /details/tables/{item}/{id}` | A table in the details panel; `?asking=rename` or `delete`; `id` `new` for New subgroup | `200` the panel or its form; `404` without ManageStructure, or for an item or a table there is none of |
| `POST /tables/{item}/new/add`, `…/{id}/rename`, `…/{id}/delete` | Keeps New subgroup or Rename (`name`), or deletes a subgroup | `200` the subgroup in the panel, Tables beside it, or Tables alone once deleted; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /tables/{item}/reorder` | Keeps the tables' order (`ids`, comma-separated) | `200` Tables, saying why above it when refused |
| `POST /structure/reorder`, `POST /structure/category/{id}/reorder` | Keeps the order of one side's lines, or of a category's items (`ids`, comma-separated) | `200` Categories and items, saying why above it when refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Categories and items lists every category with its items in the report's order, how many it holds or that it is disabled, each item's type; the search finds a line by its name or an item's | `structure.ListOf`, `web.structureShown` | `TestWeb_R174_UC012_CategoriesAndItemsListAsTheAppsScreen` |
| R18, R19: each side shows its main categories and the items standing alone | `structure.ListOf`, `web.structureShown` | `TestWeb_R193_R18_R19_EachSideShowsItsMainCategoriesAndTheItemsStandingAlone` |
| R19: a main category is made on its side, filled, emptied and deleted | `structure.CreateCategory`, `MoveItem`, `DeleteCategory` | `TestWeb_R193_R19_AMainCategoryIsMadeFilledEmptiedAndDeleted` |
| R18, G11: an item is added standing alone on its side, its sets following its type | `structure.CreateItem`, `web.sideChoice` | `TestWeb_R193_R18_AnItemIsAddedStandingAloneOnItsSide` |
| New category, Rename, Disable and Enable, Add item with its side and type, an item's Rename, Change type, table percentages, Disable and Enable, as the app's dialogs and menus: a name of 1 to 100 letters, one capital item a project, no type change for an item with entries | `structure.CreateCategory`, `RenameCategory`, `ActivateCategory`, `CreateItem`, `RenameItem`, `ChangeItemType`, `SetTablePercentages`, `ActivateItem` | `TestWeb_R174_UC012_CategoriesAndItemsChangeAsTheAppsDialogs` |
| A row moves among its own and the order is kept, as the periodic report's; an order that is not exactly the list's is refused (AC-39.1, D1) | `structure.ReorderCategories`, `structure.ReorderItems`, `web.reorderRows` | `TestWeb_R174_D1_ARowMovesAmongItsOwnAndTheOrderIsKept` |
| Tables lists an item's tables in its sheet's order with their kind and approved entries, searched by name; New subgroup only on an item that takes purchases | `entries.ItemTablesOf`, `web.tablesShown` | `TestWeb_R174_UC012_TablesListAsTheAppsScreen` |
| New subgroup, Rename and Delete asked first as the app's: a name of 1 to 100 letters, the general table never renamed; the order kept, refused when it is not exactly the item's tables (AC-46.8) | `structure.CreateSubgroup`, `RenameSubgroup`, `DeleteSubgroup`, `ReorderTables` | `TestWeb_R174_UC012_NewSubgroupRenameAndDeleteAsTheAppsDialogs` |
| Tables are for whoever shapes the structure; a finished project changes nothing; a failing database answers 500 | `web.site.keepTable`, `web.site.reorderTables` | `TestWeb_R174_UC012_TablesAreForWhoeverShapesTheStructure` |
| A tab opened for one record - a person's Permissions, a set's Columns, a list's choices or an item's Tables - shows it again when its title is pressed or the page opens anew; a side menu's tab opens fresh | `web.recordTabs`, `web.view.recordOf` | `TestWeb_R174_ATabOpenedForOneRecordShowsItAgain` |
| Categories and items is for whoever shapes the structure; a finished project shows it without handles or actions and changes nothing (AC-04.1); a failing database answers 500 | `web.page.mayShape`, `web.site.keepStructure` | `TestWeb_R174_StructureIsForWhoeverShapesItAndAFinishedProjectChangesNothing` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The item picker on the entry screens | The entry use cases, through `GET .../categories/offered` |
| Printing in the order set here (AC-39.1) | The periodic report, which reads `SortOrder` |
