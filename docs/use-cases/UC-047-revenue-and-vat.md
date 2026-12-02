[Documentation](../README.md) › [Use cases](../README.md) › UC-047, UC-048, UC-056

# UC-047, UC-056: Revenue and the VAT statement

**Purpose:** record money that comes in other than capital, and give the VAT statement of any period as the accountant's workbook.

**No Revenue screen and no sales invoice** (the owner, 8 Nov 2026: "remove those completely"). Revenue is entered from Add entry, on a revenue item's table, waits for approval, and shows in القيود with every other entry, where an approved one is removed by whoever holds the removal (redix-api #119). The sales invoice, its route and its table went; RedixReal held none. The VAT statement keeps its purchases.

**Who uses it:** whoever holds `MoveMoney` records; everyone who reads the project reads; whoever holds `GenerateReports` takes the statement's workbook (redix-api #131).

| Route | What it does |
| --- | --- |
| `POST /projects/{id}/entries` with `{ id, itemId, tableId, date, amount, accountId, description, attachmentId, submit }` | Records revenue on a revenue item's table, whose type says what it is: a VAT refund, a sale or other revenue, as a draft or sent for approval; anything but a table on offer to the caller answers `unknownTable` (redix-api #110) |
| `GET /projects/{id}/vat-statement/xlsx?from=&to=` | The statement's workbook (UC-053) |

**REDIX stores no VAT** (redix-api #96, D4; the owner, 7 November 2026: "store only the invoice amount; the VAT is printed in the report without storing it"). `VatStatement` is the one owner of what the statement holds: the period's approved purchases and approved sales invoices, quarter by quarter, each a total with its date, its party, its party's VAT number and what it was. The workbook works the VAT out of each total with a formula at the configured rate, `vatRatePercent` (D18, D19): `VAT = total × rate ÷ (100 + rate)`, on every row, whether its party has a VAT number or not: an empty number means nothing (the owner, 7 Nov 2026: "if no vat number added when adding new supplier that is means nothing").

`ProjectFigures` splits revenue into capital, VAT refunds, sales and other by the type of the revenue item each entry came in on (BR-07).

**A VAT refund is plain revenue** (D23): it has no quarter and no statement to compare with.


**Revenue items (UC-068, FR-28, FR-38).** Revenue is recorded on items, as expenses are: an item of type `Sale`, `VatRefund` or `OtherRevenue` (`RevenueDetails.ItemId`, `SubgroupId`). The type lives only on the item. The template and every project hold three revenue categories of one item each: استرجاع ضرائب, إيرادات أخرى, and فلوس البيع المودعة بالحساب holding البيع.

Each test named `Class.Name` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/Class.Name`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| D23: a refund is plain revenue that raises revenue and surplus | `RevenueTable` | `TestD23_AC28_1_ARefundIsPlainRevenueThatRaisesRevenueAndSurplus` |
| UC-026: a credit note and a reversal take away from the statement what their bills counted | `entries.VatQuarters` | `TestAC32_1_AC32_2_D19_UC026_TheStatementListsTheApprovedPurchasesPerQuarter` |
| Other revenue reaches its account; a revenue entry has no period since findings row 149 | `RevenueTable`, `AccountMoney` | `TestR10_FR28_RevenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| Only whoever moves money records revenue | `MapProjectChanges(MoveMoney)` | `TestOnlyWhoeverMovesMoneyRecordsRevenueOnAnItemTheListOffers` |
| FR-28: revenue goes on a revenue item's table, and an entry on an expense table is an expense (redix-api #110) | `entries.offered` | `TestR10_FR28_RevenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| AC-46.7: the summary keeps revenue categories apart from expense ones | `reports.SummaryOf` | `TestAC46_7_BR06_TheSummarysRevenueCategoriesAddUpToTheRevenueForEveryReader` |
| BR-06, AC-46.7: the summary's revenue side is its revenue categories, رأس المال first as the structure orders it (redix-api #109), adding up to the revenue for every reader, as the periodic report's does | `reports.SummaryOf`, `ItemTotals` | `TestAC46_7_BR06_TheSummarysRevenueCategoriesAddUpToTheRevenueForEveryReader` |
| Removing an approved sale takes it out of the revenue | `entries.Routes.delete` | `TestApp119_RemovingAnApprovedSaleTakesItOutOfTheRevenue` |
| The entries list holds revenue and partners' money with their status; a partner's money shows only to whoever sees all capital, or to that partner (BR-31) | `entries.Routes.rows` | `TestBR31_OneListHoldsRevenueAndPartnersMoneyAndAPartnersOnlyForWhoeverSeesIt` |
| redix-app #83: an entry on the list carries its description, the account it was paid from or reached and, for an expense, its payment method, which the app's shared text holds | `entries.rowView`, `entries.facts.row` | `TestRow201_UC083_AnEntryRowReadsItselfAndTheListGivesTheNewestAsAsked` |
| A waiting revenue or partner entry is deleted with everything it holds | `entries.removeRows` | `TestAWaitingRevenueOrPartnerEntryIsDeletedWithEverythingItHolds` |
| The revenue list and the sales invoice are gone | `entries.Map` | `TestTheRevenueListAndTheSalesInvoiceAreGone` |
| AC-32.1, D19: the statement lists approved purchases with their supplier and what was bought | `entries.VatQuarters` | `TestAC32_1_AC32_2_D19_UC026_TheStatementListsTheApprovedPurchasesPerQuarter` |
| AC-32.2: a custom period across quarters has a section per quarter | `entries.VatQuarters` | `TestAC32_1_AC32_2_D19_UC026_TheStatementListsTheApprovedPurchasesPerQuarter` |
| Revenue takes its item as the table list offers it: an item of a disabled category answers `unknownItem` | `structure.Offers` | `TestOnlyWhoeverMovesMoneyRecordsRevenueOnAnItemTheListOffers` |
| AC-28.1: a VAT refund is plain revenue, raising revenue and the surplus; it has no quarter, so no difference with a quarter's VAT is shown (redix-api #96 D23) | `accounts.FiguresOf` | `TestD23_AC28_1_ARefundIsPlainRevenueThatRaisesRevenueAndSurplus` |
| FR-32, FR-47: the VAT statement is its workbook, for the period asked, a sheet per quarter in Excel's own look, each approved purchase with its supplier's VAT number, and its VAT and its amount before VAT formulas on its total at the configured rate; a period ending before it starts answers `invalidPeriod` (redix-api #96 D5, D18, D19) | `reports.Routes.vatWorkbook`, `reports.vatWorkbookOf` | `reports.TestRow267_TheVatWorkbookIsInExcelsOwnLookCalibri11WithNoPageSetup`, `TestR129_APurchaseWithNoSupplierIsOnTheVatStatementWithNoPartyAndNoVatNumber` |
| BR-17, AC-32.3: a bill declared in a later quarter, and the exceptions list. **Retired 7 Nov 2026:** a bill is in the quarter of its date and there is no exceptions list; the workbook works the VAT out of every total, whatever its party's number, and the accountant clears a row a seller charged none on (the owner, redix-api #96 D18 to D20) | - | - |
| FR-42, AC-42.1: the sales invoice. **Retired 8 Nov 2026:** the Revenue screen and the sales invoice were removed completely (the owner) | - | - |

The workbook's formula and its rate are proved by `TestD18_AC47_1_D19_TheVatWorkbookWorksVatOutOfEachTotalAtTheConfiguredRate` (UC-053).
