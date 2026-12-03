[Documentation](../README.md) › [Use cases](../README.md) › UC-040 to UC-044

# UC-040 to UC-044: Money that moves without an expense

**Purpose:** check the accounts against the books, move money between them, and record what is put in and taken out.

**Who uses it:** whoever holds `MoveMoney`, which Finance does, enters these from Add entry, and they wait for approval like an expense (BR-30, reworded 8 Nov 2026, redix-api #101). Everyone who reads the project sees the accounts and the difference, and the tables ticked for them (BR-31).

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/reconciliations/latest` | The surplus, the latest balances, the difference |
| `POST /projects/{id}/reconciliations` | Keeps what each account really holds |
| `POST /projects/{id}/entries` | Keeps money put in, or taken out when the choice taken in `columnValues` carries −, as «سحب مبلغ» does, as a draft or sent for approval, in any table of a revenue item (redix-api #110, #129, #193 R36) |

`accounts.FiguresOf` is the one owner of revenue and surplus. `entries.Record` is the one way every entry is recorded, revenue as an expense (redix-api #110). An approved movement is removed as any approved entry is (redix-api #119), and nothing is reversed.

**One way in.** Since 8 November 2026 (redix-api #101) capital is entered from Add entry, where `GET /entry-tables` offers whoever holds `MoveMoney` the revenue items with their tables; «رأس المال» is one of them since 3 December 2026, each person whose money it is one of its tables (redix-api #193 R33), and capital is revenue (BR-06). Withdrawing more than was put in is taken (G23). A movement is a contribution or a withdrawal only: settlement and exit, carry to another project, in kind and refundable advance went with حركة, with the carry route and the carry's link. RedixReal held none of them.

**No partner's pocket.** An expense is paid only from an account added in Accounts (redix-api #96, D24), and someone paying with their own money puts it in «رأس المال» first (D27), so UC-045 "Expense paid from a partner's money" went on 7 November 2026. The pocket account each partner used to get went with it (redix-api #99), and the reconciliation has no "owed to partners" line.

**Transfers between accounts came back on 10 November 2026** (redix-app #89 R3, the owner: "return back transfer between accounts"), as an action on Accounts for whoever holds `MoveMoney`: `POST /projects/{projectId}/transfers`, `accounts.Routes.transfer`, each transfer moving both accounts' balances (R2). They had been removed on 8 November ("remove this feature completely"); RedixReal held none.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| BR-12, redix-api #107 R3: a transfer is dated within its project's period and never after its today in its zone, as an entry is (`invalidDate`); the app alone checked it, and the web stored the zero date of a date it could not read | `accounts.Transfer`, `zones.MayDate` | `TestBR12_ATransferIsDatedWithinItsProjectAsAnEntryIs`, `TestWeb_R168_FR23_TransferMovesMoneyBetweenTwoActiveAccounts` |
| AC-24.1, BR-08: the difference is the actual balances less the surplus | `accounts.LatestOf`, `accounts.Figures.Surplus` | `TestAC24_1_BR08_R215_TheDifferenceIsTheActualBalancesLessTheSurplus` |
| A reconciliation takes none of another project's accounts (`unknownAccount`), may leave accounts out, each shown unchecked, and refuses an empty one (`nothingCounted`). Until 24 Nov it needed every active account (`accountMissing`), which the owner dropped (redix-api #107 D1) | `accounts.Enter` | `TestFR24_ACountMayLeaveAccountsOutButNotEveryOneAndNoneOfAnotherProject` |
| What each account really held is a row of `reconciliation_balances`, named in the plural (findings row 215) | The table `reconciliation_balances`, `db/migrations/00001_schema.sql` | `TestAC24_1_BR08_R215_TheDifferenceIsTheActualBalancesLessTheSurplus` |
| A movement takes its receipt when there is one and needs none, like every entry; "paid in cash" and its reason are gone, and a reason already typed joined the entry's notes, now its description (the owner, 8 Nov 2026; AC-25.1 retired) | `entries.Record`; .NET's migration `CapitalReceiptIsOptional` for the movements before | `TestUC109_AMovementsTextIsItsDescriptionAndItShowsItsReceipt` |
| FR-25, BR-05, redix-api #193 R36, G23: a choice marked (−) takes money out of its table, the revenue and the account, and more than was put in may be taken out | `entries.Record`, `accounts.FiguresOf` | `TestFR25_BR05_R193_R36_G23_AChoiceMarkedMinusTakesMoneyOutOfTheTableTheRevenueAndTheAccount`, `TestR193_R36_ATableOfAnyRevenueSheetTakesMoneyOutByItsSign` |
| BR-31, redix-api #193 R39: the tables of «رأس المال» are read by whoever they are ticked for | `access.Access.Sees` | `TestBR31_R193_R39_SomeoneReadsTheTablesOfRasAlMalTickedForThemAlone` |
| BR-31, redix-api #193 R37: its item report is a table per person, what was taken out taking away, for those ticked for the reader; the total counts only the tables the reader sees, each keeping its share of the whole (#184 D5, the owner, 25 Nov 2026) | `entries.ItemReportsOf`, `reports.ItemTotals` | `TestBR31_R193_R39_SomeoneReadsTheTablesOfRasAlMalTickedForThemAlone`, `TestWeb_R193_R33_D34_ARasAlMalReportShowsEachTablesShareWithTwoDecimals` |
| BR-15, redix-api #109: a table of a disabled «رأس المال» takes no movement, as an expense's disabled item takes none, yet is still renamed | `entries.offered`, `contracts.EditTable` | `TestBR15_UC109_ADisabledCapitalTakesNoMovementYetItsTableIsStillRenamed` |
| A movement's text is its entry's description, so changing the description changes what رأس المال's report shows; the copy `CapitalMovementDetails.Description` is gone (deep review, 8 Nov) | `entries.ItemReportsOf` | `TestUC109_AMovementsTextIsItsDescriptionAndItTakesAReceiptOrNone` |
| A revenue entry is saved as a draft or sent for approval, kept on the phone without a connection, and edited or fixed after a rejection, like every entry (redix-api #110) | `entries.Record` | `TestR110_R8_R13_RevenueEntriesAreKeptAsDraftsThatTellNobody`, `TestR110_R15_ARevenueEntryPostedTwiceIsOneEntry`, `TestR110_R13_R14_ARejectedRevenueEntryIsFixedAndSentAgain` |
| A revenue table is entered only by whoever holds `moveMoney`, and an expense table only by whoever holds `recordEntries` (BR-30, redix-api #193 G24); anything else answers `unknownTable` | `entries.offered` | `TestBR30_R11_ThePickerAndTheRouteOfferTheSameTables` |
| A movement waits for approval and counts only once approved; a rejected one never counts (BR-30, redix-api #101) | `entries.Record` | `TestR10_BR30_AMovementCountsOnlyOnceApprovedAndARejectedOneNever` |
| What waits names each entry's table and item, and a movement sent tells whoever approves, not who sent it (redix-api #101, #193 R38) | `structure.TableName`, `entries.facts.pending` | `TestR16_R193_R38_WhatWaitsNamesEachEntrysTableAndAMovementTellsWhoeverApproves` |
| «نوع الحركة» is the list a new project starts with, «إضافة مبلغ» (+) and «سحب مبلغ» (−), changed like any list; its sign decides whether money is put in or taken out; an entry answers the name of the choice it took, and a choice not of the list is refused (redix-api #129, #193 R9, R12, D31) | `structure.Start`, `structure.ChosenIn` | `TestR129_TheMovementTypeDecidesInOrOutAndAMovementNamesItsChoice`, `TestR193_R12_R20_R34_ANewProjectHoldsNoSheetAndAListAndASetOfItsOwn` |
| Money in and out is an entry, and the old routes are gone (redix-api #101, #193 R35) | `entries.Record` | `TestR4_R6_R193_R35_MoneyInAndOutIsAnEntryAndTheOldRoutesAreGone` |
| Whoever moves money is offered the revenue items, رأس المال among them, with their tables in their order; anyone else none (redix-api #101, #109) | `entries.Routes.entryTables`, `entries.offered` | `TestR193_R33_R101_R184_TheTablesOfRasAlMalAreInTheirOrderForWhoeverTheyAreTickedFor`, `TestBR30_R11_ThePickerAndTheRouteOfferTheSameTables` |
| AC-25.3, BR-25: an expense paid with a partner's own money makes, once approved, a capital movement or an amount owed to them. **Retired 7 Nov 2026** with the partners' pockets: a partner paying with their own money is a capital movement entered as one (the owner, redix-api #99) | - | - |
