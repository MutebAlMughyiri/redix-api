[Documentation](../README.md) › UC-012

# UC-012: Manage categories and items

**What it is for:** shaping a project's expense structure: its categories, their items and the items' subgroups (FR-05, FR-38, FR-39), which is what expenses are recorded against and what the periodic report prints, in this order. A new item inherits its columns through [UC-013](UC-013-item-columns.md).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads it.
**Issue:** redix-api #30; the app side is redix-app #31.

## Where a structure comes from

The default template is a project (`Projects.IsTemplate`) that nobody is a member of, seeded from BRS section 3. A manager's own templates are hidden projects too, each named by a row of `templates` ([UC-074](UC-074-templates.md), redix-api #111), so copying from the default and copying from one of them are one copy.

A project's structure is copied **when the admin approves it** (`ProjectStructure.ApproveAsync`), never before. Registering from the sign-in page always takes the default template; someone signed in may name one of their own templates (`structureSourceId`, kept as a row of `ProjectStructureSources` until the admin decides, redix-api #111 D1, D5). Only active categories and active items are copied, with their subgroups and columns, and the default columns; never payment methods, suppliers, entries, contracts or balances (AC-05.2, #111 R10).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/categories` | `ReadProject` | `200` every category and item, disabled ones included, in the order of the report |
| `GET /projects/{projectId}/categories/offered?itemType=` | `ReadProject` | `200` what an entry of `purchases` or `contractorPayments` may choose from; `400` for another word. The entry use cases call it |
| `POST /projects/{projectId}/categories` with `{ name }` | `ManageStructure` | `201` the category, at the end; `400` `invalidName` |
| `POST /projects/{projectId}/categories/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder` |
| `PUT /projects/{projectId}/categories/{categoryId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/items` with `{ name, type }` | `ManageStructure` | `201` the item, at the end, with its general group; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/categories/{categoryId}/items/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/items/{itemId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404` |
| `POST /projects/{projectId}/items/{itemId}/disable`, `/enable` | `ManageStructure` | `200`; `404` |
| `POST /projects/{projectId}/items/{itemId}/subgroups` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName` or `itemTakesNoPurchases`; `404` |
| `PUT /projects/{projectId}/items/{itemId}/subgroups/{subgroupId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `generalSubgroup` |
| `GET /projects/{projectId}/items/{itemId}/tables` | `ReadProject` | `200` the item's tables in the order its sheet prints them: its general table (named after the item), each named subgroup, each contract's payments (named after its contractor), with how many approved entries each holds; `404` |
| `POST /projects/{projectId}/items/{itemId}/tables/reorder` with `{ ids }`, every subgroup and contract of the item | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `GET /projects/{projectId}/entry-tables` | `ReadProject` | `200` every table an expense may go into (redix-app #84): each active category's items taking purchases or contractor payments, `{ id, name, items: [{ id, name, tables: [{ id, kind, name }] }] }`, each item's tables in its sheet's order. An item's general and named tables show when it takes purchases, its active contracts when it takes contractor payments; an item or a category with nothing to offer, and every revenue item, is left out |
| `DELETE /projects/{projectId}/items/{itemId}/subgroups/{subgroupId}` | `ManageStructure` | `200`; `404`; `409` `generalSubgroup` or `subgroupInUse` |
| `PUT /projects/{projectId}/items/{itemId}/type` with `{ type }` | `ManageStructure` | `200`; `404`; `409` `itemHasEntries` or `itemHasContract`, except an item of purchases or of contractor payments becoming both, which every entry and contract stays valid for |
| `PUT /projects/{projectId}/items/{itemId}/table-percentages` with `{ isOn }` | `ManageStructure` | `200`; `404`. Whether the item's sheet in the periodic report calculates each table's percentage (AC-46.9); off until chosen, in the History table |

Every change also answers `409` `projectFinished` in a finished project. `type` is an expense type, `purchases`, `contractorPayments` or `both`, or a revenue type, `sale`, `vatRefund` or `otherRevenue` (UC-068, FR-38): the type says the item's side. Entering an expense offers the items of its type or of both; entering revenue of any kind offers every revenue item. A revenue item asks no columns (`revenueTakesNoColumns`), and its type changes, even across sides, only while no entry names it.

## Tables

| Table | Holds |
| --- | --- |
| `Categories` | A project's categories: name, place in the report, whether active |
| `Items` | A category's items: name, type, place in the report, whether active |
| `Subgroups` | An item's groups, a general one named `''` in each, so an entry always has a subgroup and reports never special-case it; its place among the item's tables |
| `Contracts.SortOrder` | A contract's place among its item's tables, in the same order as the item's subgroups (.NET's migration `ContractTableOrder`: after the subgroups, in the order the contracts were added) |
| `Projects.IsTemplate` | The default template |
| `ProjectStructureSources` | The template a waiting registration chose, dropped once the admin approves or rejects it; no row for the default (redix-api #111 D5) |

## Rules and where they live

Each test named without `Test` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/<Class>.<name>`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| An item a contract names keeps its type, or that contract's payments would be refused | `structure.Routes.changeItemType` | `CategoriesTests.AnItemAContractNamesKeepsItsType` |
| redix-api #109: رأس المال (`ItemType.Capital`) is a revenue type whose tables are its partners: an item with partners keeps its type (`409` `itemHasPartners`), and it takes no sub-table (`itemTakesNoPurchases`) | `structure.Routes.changeItemType`, `AddSubgroup`, `structure.ItemType.hasSubgroupTables` | `CategoriesTests.UC_109_ACapitalItemStaysOneWhilePartnersAreItsTablesAndTakesNoSubTable` |
| redix-api #109: every project starts with رأس المال, a category of its own first among the revenue, its item calculating each partner's share | `structure.Copy`, from the template seeded in migration 00004; .NET's migration `CapitalIsATable` for projects made before | `CategoriesTests.UC_109_EveryProjectStartsWithRasAlMalACategoryOfItsOwnFirstAmongTheRevenueWhoseSheetGivesEachPartnersShare`, `TheTemplateHoldsTheCategoriesAndItemsOfTheBrs` |
| BR-31, redix-api #109: a project has one رأس المال; a second capital item, added or by a type change, answers `409` `capitalItemExists`, since its total would show one partner's balance to every reader | `structure.change.refuseASecondCapital` | `CategoriesTests.BR_31_UC_109_AProjectHasOneCapitalItemSoNoSecondOneShowsOnePartnersBalance` |
| BR-31, redix-api #109: رأس المال's tables show every partner to whoever sees all capital, their own to a partner, none to anyone else | `entries.Routes.itemTables`, `PartnerSight` | `CategoriesTests.BR_31_UC_109_RasAlMalsTablesShowEveryPartnerToWhoeverSeesAllCapitalTheirOwnToAPartnerAndNoneToAnyoneElse` |
| redix-api #109: revenue goes into every revenue item but رأس المال, and a capital item is offered only for a partner | `structure.ItemType.OfferedFor` | `CategoriesTests.UC_109_RevenueGoesIntoEveryRevenueItemButRasAlMalAndAPartnerIntoNothingElse` |
| The template holds the categories and items of BRS section 3 | `StructureSeed` | `CategoriesTests.TheTemplateHoldsTheCategoriesAndItemsOfTheBrs` |
| A template chosen at registration is a row of its own, with its History line, until the admin decides; choosing the default keeps none; an earlier project or another person's template is refused `unknownSource` (redix-api #111 D1, D5) | `projects.Create`, `projects.decideProject` | `TestR111_D1_R4_ANewProjectStartsFromTheDefaultOrTheMakersTemplateOnly`, `TestR111_D5_ATemplateAWaitingRegistrationStartsFromIsKept` |
| The category تكلفة الأراضي holds one item, تكلفة الأرض, of both types, because an entry needs an item (BRS section 3 lists it empty) | `StructureSeed` | `CategoriesTests.LandCostCanBeRecordedBecauseItsCategoryHoldsOneItemOfBothTypes` |
| A subgroup no entry uses is removed, and one added later still goes last; the general one is never removed | `structure.Routes.deleteSubgroup`, `AddSubgroup` | `CategoriesTests.ASubgroupNoEntryUsesIsRemoved`, `ASubgroupAddedAfterARemovalStillGoesLast`, `ASubgroupAnEntryUsesIsNotRemoved`, `TheGeneralSubgroupIsNeverRemoved` |
| An item's tables, its general one, its subgroups and its contracts, reorder as one list, which is the order of its sheet; a new subgroup or contract goes last (AC-46.8) | `structure.Routes.reorderTables`, `Tables`, `structure.NextTablePlace` | `CategoriesTests.AC_46_8_AnItemsTablesAreReorderedAsOneListTheGeneralOneToo`, `AC_46_8_AnItemListsItsGeneralTableEachSubgroupAndEachContractWithTheirEntriesAndANewTableGoesLast`, `AnOrderOfTablesNamesEveryTableExactlyOnce`, `OneProjectsRoutesNeverReachAnothersSubgroups` |
| A sub-table holds purchases, so an item that takes none has no sub-table (the owner, 7 Nov 2026) | `structure.Routes.addSubgroup` | `CategoriesTests.SubTable_AnItemThatTakesNoPurchasesHasNoSubTable` |
| A sub-table added is offered to an expense and takes a purchase | `entries.Routes.entryTables`, `entries.Record` | `CategoriesTests.SubTable_ASubTableAddedIsOfferedAndTakesAPurchase` |
| An item of purchases or of contractor payments may become both whatever it holds | `structure.Routes.changeItemType` | `CategoriesTests.SubTable_AnItemOfContractorPaymentsWithAContractMayBecomeBoth`, `SubTable_AnItemOfPurchasesWithAnEntryMayBecomeBoth` |
| R10: an expense is offered an item's general table, each named one and each active contract, in its sheet's order | `entries.Routes.entryTables`, `entries.offered` | `CategoriesTests.R10_AnItemOffersAnExpenseItsGeneralTableEachNamedOneAndEachActiveContractInItsSheetsOrder` |
| R7: no disabled item or category, and no item without a table is offered; revenue items are offered only to whoever moves money (redix-api #101) | `entries.Routes.entryTables` | `CategoriesTests.R7_NoDisabledItemOrCategoryAndNoItemWithoutATableIsOffered` |
| An item's type changes while no entry names it, in the History table, old and new | `structure.Routes.changeItemType` | `CategoriesTests.AnItemsTypeChangesWhileItHasNoEntriesAndIsOfferedAsItsNewTypeIs`, `AChangedTypeIsInTheHistoryOldAndNew`, `AnItemWithAnEntryKeepsItsType`, `OnlyFinanceChangesATypeAndNeverAnotherProjects` |
| A changed type asks the default columns of the new type, and keeps what a person added | `structure.Routes.changeItemType` | `CategoriesTests.AChangedTypeAsksTheColumnsOfTheNewTypeAndKeepsWhatAPersonAdded`, `ChangingATypeThereAndBackLeavesOneOfEachColumn` |
| FR-38: an item is added on its side, and revenue entry offers every revenue item and no expense one | `structure.ItemType.OfferedFor` | `CategoriesTests.FR_38_AnItemIsAddedOnItsSideAndRevenueEntryOffersEveryRevenueItemAndNoExpenseOne` |
| FR-38: a revenue item asks no columns | `structure.Routes.addToItem`, `structure.Routes.addToTemplate` | `CategoriesTests.FR_38_ARevenueItemAsksNoColumns` |
| Every item has a general subgroup | `structure.change.addTemplateColumns`, `db/migrations/00004_template.sql` | `CategoriesTests.EveryItemHasAGeneralSubgroup`, `AnItemIsAddedWithItsTypeAtTheEndOfItsCategoryWithItsGeneralGroup` |
| Every approved project starts with its own copy of the structure | `structure.Copy` | `CategoriesTests.ApprovingCopiesTheTemplateIntoRowsOfTheProjectsOwn`, `ThePublicRegistrationStartsFromTheTemplateWhenApproved` |
| A waiting or rejected project has no structure | `structure.Copy` | `CategoriesTests.AWaitingOrRejectedProjectHasNoStructure` |
| A project copies its template's tables and columns, and nothing else (AC-05.2, redix-api #111 R10) | `structure.Copy`, `structure.CopyInto` | `TestFR05_R111_ATemplateGivesItsActiveTablesAndColumnsAndNoPaymentMethod`, `TestR111_R10_ATemplateHoldsTheTablesAndColumnsAlone` |
| What was disabled is not copied | `structure.copyCategories` | `TestFR05_R111_ATemplateGivesItsActiveTablesAndColumnsAndNoPaymentMethod` |
| Only a project the caller reads can be copied (BR-33) | `projects.Routes.create` | `CategoriesTests.AnEarlierProjectTheCallerCannotReadCannotBeCopied`, `TheTemplateItselfCannotBeNamedAsAnEarlierProject` |
| Nobody sees the template | Nobody holds a permission in it | `CategoriesTests.NobodySeesTheTemplate` |
| A change in one project touches nothing else (BR-33) | Each project's own rows | `CategoriesTests.AChangeInOneProjectLeavesTheTemplateAndOtherProjectsAlone` |
| One project's route never reaches another's rows (BR-33) | `structure.change.item` and the category lookups | `CategoriesTests.ARouteOfOneProjectNeverReachesAnothersRows` |
| The order set here is the order of the report (AC-39.1) | `structure.Routes.reorderCategories`, `structure.Routes.reorderItems` | `CategoriesTests.TheOrderOfCategoriesIsTheOrderTheReportReads`, `TheOrderOfItemsIsTheOrderTheReportReads` |
| An order names every row exactly once | `structure.inOrder` | `CategoriesTests.AnOrderMustNameEveryRowExactlyOnce` |
| A disabled item leaves entry and stays listed; no item or category can be deleted (AC-05.3, BR-15) | `structure.ItemType.OfferedFor`; no delete route exists | `CategoriesTests.ADisabledItemDisappearsFromEntryAndStaysListed`, `NothingInTheStructureCanBeDeleted` |
| A disabled category takes its items out of entry | `structure.Offers` | `CategoriesTests.ADisabledCategoryTakesItsItemsOutOfEntryAndStaysListed` |
| What was disabled can be enabled | `structure.Routes.activateItem`, `structure.Routes.activateCategory` | `CategoriesTests.ADisabledItemComesBackWhenEnabled` |
| An item is offered only for what its type allows (AC-38.1) | `structure.ItemType.OfferedFor` | `CategoriesTests.APurchasesItemIsNotOfferedForContractorPayments`, `AContractorPaymentsItemIsNotOfferedForPurchases` |
| A new item reaches Field at their next read (AC-05.1) | `structure.Routes.offered` | `CategoriesTests.ANewItemIsOfferedToFieldAtOnce` |
| A name has 1 to 100 characters, spaces around it trimmed | `projects.newProject` | `CategoriesTests.ACategoryAnItemOrASubgroupNeedsANameOfAtMost100Characters` |
| The general subgroup has no name to change | `structure.Routes.renameSubgroup` | `CategoriesTests.TheGeneralSubgroupHasNoNameToChange` |
| Everyone with access reads; only Finance changes | `access.ManageStructure` | `CategoriesTests.EveryoneWithAccessReadsTheStructureAndOnlyFinanceChangesIt` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, an endpoint filter | `CategoriesTests.AFinishedProjectRefusesEveryChangeAndStaysReadable` |
| A subgroup an expense or revenue is kept on is not removed (`subgroupInUse`); "is anything kept on it" has one owner for items and subgroups | `structure.Routes.deleteSubgroup`, `ItemHasEntriesAsync` | `CategoriesTests.ASubgroupAnEntryUsesIsNotRemoved`, `ASubgroupRevenueIsKeptOnIsNotRemoved` |

## On the web: Categories and items (redix-api #174)

The web's Categories and items is the app's screen in the shell, its item in the side menu for whoever shapes the structure: New category, gray in a finished project; the hint that dragging sets the order of the periodic report; a search finding a category by its name or an item's; then each category, how many items it holds or that it is disabled, with its items under it and their type, from `structure.ListOf`, the function `GET /projects/{id}/categories` answers. A row opens the category or the item in the details panel with what the app's card and row menu offer: a category's Add item (its name, then the side and the type, as the app's choice), Rename, and Disable or Enable; an item's Columns, Rename, Tables, Change type, the table percentages ticked, and Disable or Enable. Each keeps through the rule the app's route runs: `structure.CreateCategory`, `RenameCategory`, `ActivateCategory`, `CreateItem`, `RenameItem`, `ChangeItemType`, `SetTablePercentages`, `ActivateItem`, run through the shared changes.Writer. A row moves among its own by dragging it, or with Alt+Up and Alt+Down (D1), and the order is kept through `structure.ReorderCategories` or `structure.ReorderItems`. Whoever may not shape it, or in a finished project, sees the list without handles or actions (AC-04.1). Columns opens the item's Columns, on UC-013's web section. Tables opens the item's tables in a tab, as the app's screen: New subgroup, gray unless the item takes purchases; the hint that its sheet prints them in this order; a search by name; each table, its kind and how many approved entries it holds, from `entries.ItemTablesOf`, the function `GET …/items/{itemId}/tables` answers. A named subgroup offers Rename, and Delete asked first as the app's swipe asks; the item's general table neither. They keep through `structure.CreateSubgroup`, `RenameSubgroup` and `DeleteSubgroup`; a table moves by dragging it or with Alt+Up and Alt+Down while the whole list shows, kept through `structure.ReorderTables`. A tab opened for one item, Columns or Tables, shows that item again when its title is pressed or the page opens anew. Its pages are in `go-backend/web` (`structure.go`, `structure.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/categories?text=` | Categories and items, searched | `200` the tab's content; the item stays out of the menu without ManageStructure |
| `GET /details/structure/category/{id}`, `GET /details/structure/item/{id}` | A category or an item in the details panel; `?asking=rename` or, a category's, `item` (Add item), an item's, `type` | `200` the panel or its form; `404` without ManageStructure, or for one the project does not hold |
| `GET /details/structure/category/new` | New category's form | `200` the form |
| `POST /structure/category/new/add`, `POST /structure/category/{id}/rename`, `…/disable`, `…/enable`, `…/item` | Keeps New category or Rename (`name`), disables or enables a category, adds an item (`name`, `type`) | `200` the category or the item added in the panel, Categories and items beside it; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /structure/item/{id}/rename`, `…/type`, `…/percentages`, `…/disable`, `…/enable` | Keeps an item's Rename (`name`), Change type (`type`), table percentages (`held` while ticked), Disable or Enable | as above |
| `GET /tab/itemTables?item={id}&text=` | An item's Tables, searched | `200` the tab's content; its title only for an item the project does not hold |
| `GET /details/tables/{item}/{id}` | A table in the details panel; `?asking=rename` or `delete`; `id` `new` for New subgroup | `200` the panel or its form; `404` without ManageStructure, or for an item or a table there is none of |
| `POST /tables/{item}/new/add`, `…/{id}/rename`, `…/{id}/delete` | Keeps New subgroup or Rename (`name`), or deletes a subgroup | `200` the subgroup in the panel, Tables beside it, or Tables alone once deleted; or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `POST /tables/{item}/reorder` | Keeps the tables' order (`ids`, comma-separated) | `200` Tables, saying why above it when refused |
| `POST /structure/reorder`, `POST /structure/category/{id}/reorder` | Keeps the order of the categories, or of a category's items (`ids`, comma-separated) | `200` Categories and items, saying why above it when refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Categories and items lists every category with its items in the report's order, how many it holds or that it is disabled, each item's type; the search finds a category by its name or an item's | `structure.ListOf`, `web.structureShown` | `TestWeb_R174_UC012_CategoriesAndItemsListAsTheAppsScreen` |
| New category, Rename, Disable and Enable, Add item with its side and type, an item's Rename, Change type, table percentages, Disable and Enable, as the app's dialogs and menus: a name of 1 to 100 letters, one capital item a project, no type change for an item with entries | `structure.CreateCategory`, `RenameCategory`, `ActivateCategory`, `CreateItem`, `RenameItem`, `ChangeItemType`, `SetTablePercentages`, `ActivateItem` | `TestWeb_R174_UC012_CategoriesAndItemsChangeAsTheAppsDialogs` |
| A row moves among its own and the order is kept, as the periodic report's; an order that is not exactly the list's is refused (AC-39.1, D1) | `structure.ReorderCategories`, `structure.ReorderItems`, `web.reorderRows` | `TestWeb_R174_D1_ARowMovesAmongItsOwnAndTheOrderIsKept` |
| Tables lists an item's tables in its sheet's order with their kind and approved entries, searched by name; New subgroup only on an item that takes purchases | `entries.ItemTablesOf`, `web.tablesShown` | `TestWeb_R174_UC012_TablesListAsTheAppsScreen` |
| New subgroup, Rename and Delete asked first as the app's: a name of 1 to 100 letters, the general table never renamed; the order kept, refused when it is not exactly the item's tables (AC-46.8) | `structure.CreateSubgroup`, `RenameSubgroup`, `DeleteSubgroup`, `ReorderTables` | `TestWeb_R174_UC012_NewSubgroupRenameAndDeleteAsTheAppsDialogs` |
| Tables are for whoever shapes the structure; a finished project changes nothing; a failing database answers 500 | `web.site.keepTable`, `web.site.reorderTables` | `TestWeb_R174_UC012_TablesAreForWhoeverShapesTheStructure` |
| A tab opened for one record - a person's Permissions, an item's Columns or Tables - shows it again when its title is pressed or the page opens anew; a side menu's tab opens fresh | `web.recordTabs`, `web.view.recordOf` | `TestWeb_R174_ATabOpenedForOneRecordShowsItAgain` |
| Categories and items is for whoever shapes the structure; a finished project shows it without handles or actions and changes nothing (AC-04.1); a failing database answers 500 | `web.page.mayShape`, `web.site.keepStructure` | `TestWeb_R174_StructureIsForWhoeverShapesItAndAFinishedProjectChangesNothing` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The item picker on the entry screens | The entry use cases, through `GET .../categories/offered` |
| Printing in the order set here (AC-39.1) | The periodic report, which reads `SortOrder` |
