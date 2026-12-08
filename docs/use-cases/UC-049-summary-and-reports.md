[Documentation](../README.md) › [Use cases](../README.md) › UC-049, UC-050, UC-051, UC-063

# UC-049, UC-050, UC-051, UC-063: The summary, the item report, the contracts, completion and cost

**Purpose:** give a project's figures at a glance, everything spent on one item, each contract's value, paid and remaining, and how far the work has come.

**Who uses it:** everyone who reads the project reads the summary and the contracts; an item's report and a contract's are for whoever holds `SeeReports` (redix-api #131).

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/summary` | Revenue, expenses, the surplus, the reconciliation difference, what waits as two figures (`WaitingFigures`), each category and item's total with how many approved entries it holds (`entryCount`) and, for an item, how many of its tables hold one (`tableCount`, findings row 328), the completion |
| `GET /projects/{id}/reports/items/{itemId}` | An item's tables, contracts among them, in their order, whether they show their percentages (`showsTablePercentages`, redix-api #193 R37), and whether its category holds other items too (`categoryHoldsOthers`: one holding this item alone is this item, and no screen names it; the owner, 8 Dec 2026) |
| `GET /projects/{id}/reports/contracts/{contractId}` | One contract's table, as the Contracts screen opens it: its item's report holding that contract alone (the owner, 12 Nov 2026); another project's contract is not found |
| `GET /projects/{id}/contracts` | Each contract's value, paid, remaining and overrun (UC-020), which is the contracts report |

`ItemTotals` is the one owner of what each item cost (BR-02). The summary reads it on every request, so an approval shows at once.

**Completion is computed, not typed** (the owner, 7 November 2026): `ProjectFigures.CompletionPercent` is the approved expenses as a percentage of revenue, to two decimals. It is 0 while nothing came in, and passes 100 once expenses pass revenue. UC-063 first had it typed by whoever holds `ManageProject`; cost is the approved expenses; everyone sees both.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 328 (the owner, 24 Nov 2026): each item counts its approved entries and the tables that hold one, a category its items' entries, as an item's own report counts them, the tables unticked for the caller left out; the side's page shows them beside each name, the web's and the app's | `reports.ItemTotals` | `redixweb.ReportsTest.anItemOfSeveralTablesListsThemAndATableOpensAloneUnderItsCategory` |
| AC-34.1: an approval shows at once in the surplus, the pending and the categories | `reports.SummaryOf`, `ItemTotals` | `DashboardFiguresTest.anApprovalShowsAtOnceInTheSurplusThePendingAndTheCategories` |
| The summary carries the reconciliation difference once there is one | `reports.SummaryOf` | `DashboardFiguresTest.theSummaryCarriesTheReconciliationDifferenceOnceThereIsOne` |
| UC-063: completion is expenses as a percentage of revenue; everyone sees it and the cost, and nobody types it | `reports.SummaryOf` | `DashboardFiguresTest.completionIsExpensesAsAPercentageOfRevenueEveryoneSeesItAndNobodyTypesIt` |
| AC-30.1: an item's tables, contracts among them, add up to its total | `entries.ItemReportsOf` | `ItemReportTest.anItemsTablesAndItsContractsAmongThemAddUpToItsTotal` |
| An item of another project is not found (BR-33) | `entries.Routes.itemReportRoute` | `ItemReportTest.anItemOfAnotherProjectIsNotFound` |
| An item's own columns print when they show in reports (FR-41, row 60) | `entries.ItemReportsOf` | - |
| BR-03, FR-34: a category's total is the sum of its items, the expenses the sum of the categories, and an approval shows at once in the surplus, in what waits and in the categories | `reports.SummaryOf` | `DashboardFiguresTest.anApprovalShowsAtOnceInTheSurplusThePendingAndTheCategories`, `IssueANumberedPeriodicReportTest.aReportsSummaryAddsUpAsTheStatementDoes` |
| FR-30: an item's report holds each of its tables, contracts among them, adding up to its total | `entries.ItemReportsOf` | `ItemReportTest.anItemsTablesAndItsContractsAmongThemAddUpToItsTotal` |

## On the web: projects and the home (redix-api #165)

The web lands where the app lands: the default project's home, or the list of the person's projects when none is the default (AC-37.1); signing in brings Home to the front, the tabs left open before staying behind it (findings row 324). The project button in the top bar lists them on every page; choosing one opens its home and keeps it in a cookie. The home is the project's home in the shell's content area: the summary from `reports.SummaryOf`, always open, and the custody the person holds from `accounts.ListOf`, the functions the app's routes call. The owner made the web's home its own on 23 Nov 2026 (findings rows 306, 310): one column in the middle of the page, no Hide details, Revenue and Expenses side by side with every category and its share, never folded, and no newest entries, which Entries lists; the app's home keeps its own. For whoever may see reports, a line opens what it shows: a line of one sheet, a category holding one or a sheet standing alone, opens that sheet's report at once, and a category of several unfolds on them with their totals, each opening its report, with no arrow (redix-api #201, 7 and 8 Dec 2026, the web only: the app's categories open nothing). Its pages are in `go-backend/web` (`project.go`, `home.go`, `home.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/home` | The home of the project the person works in, or their projects while they choose one | `200` the tab's content |
| `POST /project/{id}` | Chooses the project to work in | `200` the whole shell, its home in front; `404` for a project the person may not open |
| `POST /project/{id}/default` | Stars the project as the default, or clears the star | `200` the top bar's list, still open, saying so; `404` for a project the person may not open |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| With no default project the home lists the person's projects; choosing one opens its home, named in the top bar and the side menu, and keeps it | `web.site.projectOf`, `web.site.chooseProject`, `projects.List` | `redixweb.ProjectsAndTheHomeTest.withNoDefaultProjectTheHomeListsMyProjectsAndChoosingOneOpensItsHome` |
| The default project opens straight into its home (AC-37.1) | `projects.DefaultOf` | - |
| The summary is the app's: the surplus, the totals, what waits, as BR-13 writes money | `reports.SummaryOf`, `statement.Money` | `redixweb.ProjectsAndTheHomeTest.theHomeShowsTheSummaryAlwaysWithNoHideDetails`, `redixweb.ProjectsAndTheHomeTest.revenueAndExpensesShowTheirCategoriesSideBySideAndNeitherSideFolds` |
| What waits shows only to whoever may approve it | `web.page.waitsForMe` | - |
| My custody shows each active account I hold | `accounts.ListOf`, `web.site.homeTab` | - |
| A project one may not open is not chosen | `web.site.chooseProject` | - |
| A star makes a project the default, saying so, and a second clears it, as the app's star (AC-37.1) | `projects.SetDefault`, `projects.RemoveDefault`, `web.site.starProject` | - |
| A disabled item holding no approved entry leaves the summary, and a line left showing no item leaves with it, but an active main category holding no item yet (#193 D19); a disabled item holding approved money stays, so the lines add up to their side (findings row 487) | `reports.categoriesOf` | `DashboardFiguresTest.aDisabledItemHoldingNoApprovedEntryLeavesTheSummaryAndALineLeftShowingNothingLeavesWithIt`, `DashboardFiguresTest.aDisabledItemHoldingApprovedMoneyStaysInTheSummary` |
| On the web, for whoever may see reports, a line of the summary showing one sheet - a category holding one, or a sheet standing alone - opens that sheet's report at once; a category showing several unfolds on them with their totals and folds again, each opening its report; no arrow marks either, and for anyone else the lines open nothing (redix-api #201, the owner 8 Dec 2026) | `web.summarySide` | `redixweb.ProjectsAndTheHomeTest.aCategoryOfSeveralSheetsUnfoldsOnThemAndASheetOpensItsReport`, `redixweb.ProjectsAndTheHomeTest.aCategoryHoldingOneSheetOpensItsReportAtOnce`, `redixweb.ProjectsAndTheHomeTest.anItemStandingAloneInTheSummaryOpensItsReport`, `redixweb.ProjectsAndTheHomeTest.aLineOfTheSummaryOpensNothingForWhoeverMayNotSeeReports` |
| The web's home shows the summary always and lists no entries; Add entry opens Add entry for whoever may enter expenses (findings row 306) | `web.home`, `web.page.mayEnterExpenses` | `redixweb.ProjectsAndTheHomeTest.theHomeListsNoEntriesAndAddEntryStandsGrayForWhoeverMayNotEnterThem`, `redixweb.ProjectsAndTheHomeTest.theHomeShowsTheSummaryAlwaysWithNoHideDetails` |
| My account, at the status bar's end, opens My history, Shared settings and Sign out; the status bar is always shown (findings row 306) | `web.statusBar` | `redixweb.WorkInTheShellTest.myAccountInTheStatusBarOpensMyHistorySharedSettingsAndSignOut` |
| Settings is a list beside My account's menu, opened on hover or focus, where the app has a screen (findings row 321): the language and the appearance kept in a cookie (#175 D1), switched at once - not the count of the home's entries, the web's home listing none (findings row 306) - My name and mobile, My email with the address the account holds, Registered projects for whoever approves them, the privacy policy and the terms of use the web serves too, each an item of its own, and the version - switching project and the default are the top bar's project list's (findings row 323); who is signed in, My history and Sign out are My account's own | `web.settingsMenu`, `web.site.chooseTheme`, `legal.Privacy`, `legal.Terms` | `redixweb.WorkInTheShellTest.settingsOpensInATabFromMyAccountAndNoSideMenuItemStandsGray` |

## On the web: the item reports (redix-api #171)

Reports' Expenses and Revenue open each side's item reports in a tab, laid out as the owner approved their redesign on 23 Nov 2026 (mock https://claude.ai/artifact/XUBAJZEyYdiPEnd21C4PnD, private): the side's total and how many items it holds, then one grid whose categories fold open onto their items - each with its total and its share of the side, from `reports.SummaryOf` as the person sees it (BR-31); the search keeps a category whose name it finds whole, otherwise the items it finds, and opens every category it keeps. An item opens its report in a tab called by the item's name, from `entries.ItemReportIn`, the function `GET /projects/{id}/reports/items/{itemId}` calls too: the way back (the side; the category, when it holds other items too; the item; and the table open, when the item holds others: a level holding one thing is that thing, the owner 8 Dec 2026), the item's total with how many entries and tables it holds, then its tables in their order - those the person sees, one without a name called by the item's (redix-api #193 R30) - each with how many entries, its latest day and its total, and its share of the item when the item shows table percentages (R37), to two decimals (D34); a contract's with its value and what remains, overrun in brackets (R32). A table opens alone (`?table=`), and an item holding one table opens on it at once, with no list of one row before it (the owner, 8 Dec 2026): its entries with their number, the columns the item prints and the amount, an entry opening in the details panel, and the total under them. A contract opens alone the same way, its value, paid, remaining and overrun said; Contracts' panel opens a contract there too. The tab keeps what it shows - the item, the contract or the table - when pressed again or after a reload (findings row 327). The side's grid shows no entry count, the summary holding none (findings row 328).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/expenses?text=`, `GET /tab/revenue?text=` | A side's item reports, searched | `200` the tab's content |
| `GET /report-file/item/{itemId}/pdf\|xlsx`, `GET /report-file/contract/{contractId}/pdf\|xlsx` | An item's or a contract's report as a file | `200` the file; `403` without GenerateReports; `404` for one the person may not see, or another format |
| `GET /tab/itemReport?item=&text=`, `GET /tab/itemReport?item=&table=&text=`, `GET /tab/itemReport?contract=&text=` | An item's report with its tables and contracts, one of its tables alone, or a contract alone, searched | `200` the tab's content; for an item or contract the person may not see, that it could not be shown |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Each side's categories with their totals and shares, folding open onto their items, which open their reports; an item's report lists its tables and contracts, each opening alone, overrun said, and an item holding one table opens on it at once; the way back names a category or a table only beside others (the owner, 8 Dec 2026); a contract's report holds that contract alone (UC-050, BR-04); the search keeps a group by its name or its members; a failing database answers 500 | `reports.SummaryOf`, `entries.ItemReportIn`, `entries.ItemReports.Of`, `entries.ContractReportOf`, `web.searchGroup`, `web.itemReportShown.table`, `web.reportPath` | `redixweb.ReportsTest.anItemOfOneTableOpensOnItAndTheWayBackNamesNeitherCategoryNorTable`, `redixweb.ReportsTest.anItemOfSeveralTablesListsThemAndATableOpensAloneUnderItsCategory`, redix-web-automation `ReportsTest` |
| A table's rows say their values in the columns the item prints, an amount column's as money, and a named table by its name | `web.reportValue`, `entries.TableReport` | - |
| An item's report tab is called by its item, and keeps its item, contract or table; a record not in the project is called «البند» | `web.site.recordTitlesOf`, `web.recordTabs` | `redixweb.ReportsTest.anItemsReportAfterAReloadAndExpensesStillShowsItsItem`, `redixweb.ReportsTest.anItemOfSeveralTablesListsThemAndATableOpensAloneUnderItsCategory` |
