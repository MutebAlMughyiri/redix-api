[Documentation](../README.md) › [Use cases](../README.md) › UC-040 to UC-044

# UC-040 to UC-044: Money that moves without an expense

**Purpose:** check the accounts against the books, record what partners put in and take out, and reckon each partner's share.

**Who uses it:** whoever holds `MoveMoney`, which Finance does, enters these from Add entry, and they wait for approval like an expense (BR-30, reworded 8 Nov 2026, redix-api #101). Everyone who reads the project sees the accounts, the difference, the total capital and their own line (BR-31).

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/reconciliations/latest` | The surplus, the latest balances, the difference |
| `POST /projects/{id}/reconciliations` | Keeps what each account really holds |
| `GET /projects/{id}/capital` | The total, and each line the caller may see |
| `GET /projects/{id}/partners/{partnerId}/movements` | One partner's movements |
| `POST /projects/{id}/entries` | Keeps a contribution, or a withdrawal when `columnValues.movementType` is the id of «سحب مبلغ», as a draft or sent for approval, the partner being its table (redix-api #110, #129) |

`ProjectFigures` is the one owner of capital, revenue and surplus. `EntryRecording` is the one way every entry is recorded, capital and revenue as an expense (redix-api #110). An approved movement is removed as any approved entry is (redix-api #119), and nothing is reversed.

**One way in.** Since 8 November 2026 (redix-api #101) a partner's money is entered from Add entry, where `GET /entry-tables` offers whoever holds `MoveMoney` the revenue items with their tables and, right after the last category holding one, each active partner in a group with no id and no name, which the app heads الإيرادات · رأس المال: capital is revenue (BR-06). A movement is a contribution or a withdrawal only: settlement and exit, carry to another project, in kind and refundable advance went with حركة, with the carry route and the carry's link. RedixReal held none of them.

**No partner's pocket.** An expense is paid only from an account added in Accounts (redix-api #96, D24), and a partner paying with their own money is a capital movement (D27), so UC-045 "Expense paid from a partner's money" went on 7 November 2026. The pocket account each partner used to get went with it (redix-api #99): adding a partner makes no account, and the reconciliation has no "owed to partners" line.

**Transfers between accounts came back on 10 November 2026** (redix-app #89 R3, the owner: "return back transfer between accounts"), as an action on Accounts for whoever holds `MoveMoney`: `POST /projects/{projectId}/transfers`, `accounts.Routes.transfer`, each transfer moving both accounts' balances (R2). They had been removed on 8 November ("remove this feature completely"); RedixReal held none.

Each test named `Class.Name` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/Class.Name`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| BR-12, redix-api #107 R3: a transfer is dated within its project's period and never after its today in its zone, as an entry is (`invalidDate`); the app alone checked it, and the web stored the zero date of a date it could not read | `accounts.Transfer`, `zones.MayDate` | `TestBR12_ATransferIsDatedWithinItsProjectAsAnEntryIs`, `TestWeb_R168_FR23_TransferMovesMoneyBetweenTwoActiveAccounts` |
| AC-24.1: the difference is the actual balances less the surplus | `accounts.LatestOf`, `accounts.Figures.Surplus` | `MoneyMovementTests.AC_24_1_TheDifferenceIsTheActualBalancesLessTheSurplus` |
| A reconciliation takes none of another project's accounts (`unknownAccount`), may leave accounts out, each shown unchecked, and refuses an empty one (`nothingCounted`). Until 24 Nov it needed every active account (`accountMissing`), which the owner dropped (redix-api #107 D1) | `accounts.Enter` | `TestFR24_ACountMayLeaveAccountsOutButNotEveryOneAndNoneOfAnotherProject` |
| What each account really held is a row of `reconciliation_balances`, named in the plural (findings row 215) | The table `reconciliation_balances`, `db/migrations/00001_schema.sql` | `MoneyMovementTests.R215_EachAccountsActualBalanceIsARowOfReconciliationBalances`, `R215_NoTableIsNamedReconciliationBalanceInTheSingular`, `MigrationStepsTests.R215_ReconciliationBalancesPlural_EveryBalanceStaysInTheTableNamedInThePlural` |
| A movement takes its receipt when there is one and needs none, like every entry; "paid in cash" and its reason are gone, and a reason already typed joined the entry's notes, now its description (the owner, 8 Nov 2026; AC-25.1 retired) | `entries.Record`; .NET's migration `CapitalReceiptIsOptional` for the movements before | `MoneyMovementTests.Simple_Entry_AMovementTakesItsReceiptWhenThereIsOneAndNeedsNone` |
| AC-25.2, AC-27.1: balances are movements, and the shares add up to 100 | `partners.Routes.capital` | `MoneyMovementTests.AC_25_2_AC_27_1_EachBalanceIsTheirMovementsAndTheSharesAddUpTo100` |
| BR-31: a partner sees the total and their own line, nobody else's | `partners.Capital` | `MoneyMovementTests.BR_31_APartnerSeesTheTotalAndTheirOwnLineAndNoOneElses` |
| BR-31, redix-api #109: رأس المال's item report is a table per partner, a withdrawal taking away: every one ticked for the reader, a partner's own always (#184 D1, D3); the total counts only the partners the reader sees, each line keeping its share of the whole capital (#184 D5, the owner, 25 Nov 2026) | `entries.Routes.itemReportRoute`, `ItemTotals` | `MoneyMovementTests.BR_31_UC_109_RasAlMalsReportIsATablePerPartnerEveryOneForWhoeverSeesAllCapitalTheirOwnForAPartnerNoneForAnyoneElseAndTheWholeCapitalForAll` |
| BR-15, redix-api #109: a partner of a disabled رأس المال takes no movement (`unknownPartner`), as an expense's disabled item takes none, yet is still renamed | `entries.partnerForm.keep`, `partners.refusalOfLogin` | `MoneyMovementTests.BR_15_UC_109_ADisabledRasAlMalTakesNoMovementYetItsPartnerIsStillRenamed` |
| A movement's text is its entry's description, so changing the description changes what the movements screen and رأس المال's report show; the copy `CapitalMovementDetails.Description` is gone (deep review, 8 Nov) | `partners.Routes.movements`, `entries.ItemReportOf` | `MoneyMovementTests.UC_109_AMovementsTextIsItsEntrysNotesSoChangingTheNotesChangesWhatTheCapitalAndItsReportShow` |
| A partner's entry or a revenue entry is saved as a draft or sent for approval, kept on the phone without a connection, and edited or fixed after a rejection, like every entry (redix-api #110) | `EntryRecording`, `PartnerTable`, `RevenueTable` | `OneEntryTests`: A_110_R8_R13 drafts, A_110_R15 a resend recorded once, A_110_R14 a rejected entry fixed, A_110_G3 a draft moved to another kind |
| A revenue item or a partner is entered only by whoever holds `moveMoney`, and an expense table only by whoever holds `recordEntries` (BR-30); anything else answers `unknownTable` | `entries.offered` | `OneEntryTests.A_110_R11_ThePickerAndTheRouteOfferTheSameTables` |
| A movement waits for approval and counts only once approved; a rejected one never counts (BR-30, redix-api #101) | `entries.add`, `PartnerTable` | `MoneyMovementTests.R10_AMovementWaitsForApprovalAndCountsOnlyOnceApproved`, `R10_ARejectedMovementNeverCounts` |
| What waits names a movement's partner and a revenue entry's item, and a movement sent tells whoever approves, not who sent it (redix-api #101) | `entries.facts.pending`, `entries.add` | `MoneyMovementTests.R16_WhatWaitsNamesAMovementsPartnerAndARevenueEntrysItem`, `R16_AMovementSentTellsWhoeverApprovesAndNotWhoSentIt` |
| «نوع الحركة» is the list of رأس المال's template, «إضافة مبلغ» (+) and «سحب مبلغ» (−), and its sign decides whether money is put in or taken out; a movement answers the name of the choice it took, and a choice not of the list is refused (redix-api #129) | `structure.change.template`, `entries.kindOf`, `partners.Routes.movements` | `MoneyMovementTests.R129_NawAlHarakaDecidesWhetherAPartnerPutsMoneyInOrTakesItOutAndTheMovementNamesItsChoice`, `R129_APartnersMoneyIsNeverTakenOutByAChoiceOfAnotherList`, `ColumnsTests.R129_RasAlMalAsksNawAlHarakaWhoseChoicesPutInAndTakeOut` |
| Only a contribution or a withdrawal is taken, and the carry route is gone (redix-api #101) | `structure.change.template`, `partners.Map` | `MoneyMovementTests.R4_R6_OnlyAContributionOrAWithdrawalIsTakenAndTheCarryIsGone` |
| Whoever moves money is offered the revenue items and رأس المال, whose tables are its partners in their order; anyone else neither (redix-api #101, #109). A partner has no active flag since findings row 148 | `entries.Routes.entryTables`, `entries.offered` | `CategoriesTests.R3_R5_R13_UC_109_WhoeverMovesMoneyIsOfferedTheRevenueItemsAndRasAlMalWhoseTablesAreItsPartnersInTheirOrder`, `R9_SomeoneWhoMovesNoMoneyIsOfferedNoRevenueItemAndNoPartner` |
| redix-api #99: a partner added makes no account, so the accounts are only those added in Accounts | `partners.Routes.add` | `MoneyMovementTests.R99_APartnerAddedMakesNoAccountSoTheAccountsAreOnlyThoseAddedInAccounts` |
