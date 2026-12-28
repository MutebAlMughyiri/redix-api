[Documentation](../README.md) › [Use cases](../README.md) › UC-047, UC-048, UC-056

# UC-047, UC-056: Revenue and the VAT statement

**Purpose:** record money that comes in, and give the VAT statement of any period as the accountant's workbook.

**No Revenue screen and no sales invoice** (the owner, 8 Nov 2026: "remove those completely"). Revenue is entered from Add entry, on a revenue item's table, waits for approval, and shows in القيود with every other entry, where an approved one is removed by whoever holds the removal (redix-api #119). The sales invoice, its route and its table went; RedixReal held none. The VAT statement keeps its purchases.

**Who uses it:** whoever holds `RecordRevenue` records; everyone who reads the project reads; whoever holds `GenerateReports` takes the statement's workbook (redix-api #131).

| Route | What it does |
| --- | --- |
| `POST /projects/{id}/entries` with `{ id, itemId, tableId, date, amount, accountId, description, attachmentId, submit }` | Records revenue on any table of a revenue item (redix-api #193 R27), as a draft or sent for approval; anything but a table on offer to the caller answers `unknownTable` (redix-api #110) |
| `GET /projects/{id}/vat-statement/xlsx?from=&to=` | The statement's workbook (UC-053), for whoever holds `SeeVat` and `DownloadVatStatement` and sees every table (findings row 522) |

**REDIX stores no VAT** (redix-api #96, D4; the owner, 7 November 2026: "store only the invoice amount; the VAT is printed in the report without storing it"). `entries.VatQuarters` is the one owner of what the statement holds: the period's approved purchases, quarter by quarter, oldest first, each a total with its date, its party, its party's VAT number and what it was, a purchase not described saying its item. The workbook works the VAT out of each total with a formula at the configured rate, `vatRatePercent` (D18, D19): `VAT = total × rate ÷ (100 + rate)`, on every row, whether its party has a VAT number or not: an empty number means nothing (the owner, 7 Nov 2026: "if no vat number added when adding new supplier that is means nothing").

`accounts.FiguresOf` adds the revenue up, whatever revenue item each entry came in on: a VAT refund is an item's name, not a kind (BR-06, BR-07, redix-api #193 R26, R27, R33). Three built-in items stand apart: «رأس المال» and «توزيعات الأرباح» are the partners' money (redix-api #226), and an entry on «المبيعات» is a sale, a kind of its own (`Sale`), counted in the sales and never in the revenue, recorded by whoever holds `RecordRevenue` (redix-api #229 R4).

**A VAT refund is plain revenue** (D23): it has no quarter and no statement to compare with.


**Revenue items (UC-068, FR-28, FR-38).** Revenue is recorded on items, as expenses are: an item of the revenue side. A project's revenue items are its own, in a main category or standing alone (UC-012, redix-api #193 R18); a new project starts with none (R34). What a revenue entry is asked comes from the project's columns its table ticks, like any entry (redix-api #196), and its movement type «سحب مبلغ» takes money out (redix-api #211 D7).

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| D23: a refund is plain revenue that raises revenue and surplus | `entries.Record` | `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| UC-026: a credit note, a purchase kept negative, takes its amount away from the statement by itself, naming no bill (redix-api #119 D4) | `entries.VatQuarters` | `BuildTheVatStatementForAPeriodTest.theStatementListsTheApprovedPurchasesPerQuarter` |
| Other revenue reaches its account; a revenue entry has no period since findings row 149 | `entries.Record`, `accounts.FiguresOf` | `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| Only whoever records revenue records it (redix-api #208 R3) | `entries.recordedWith` | `RecordAVatRefundOrSaleRevenueTest.addEntryOffersRevenueTablesOnlyToWhoeverRecordsRevenue`, `RecordAVatRefundOrSaleRevenueTest.anItemOfADisabledCategoryTakesNoRevenue` |
| FR-28: revenue goes on a revenue item's table, and an entry on an expense table is an expense (redix-api #110) | `entries.offered` | `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| AC-46.7: the summary keeps revenue categories apart from expense ones | `reports.SummaryOf` | `RecordAVatRefundOrSaleRevenueTest.theSummaryKeepsRevenueCategoriesApartAndTheyAddUpToTheRevenueForEveryReader` |
| BR-06, AC-46.7: the summary's revenue side is its revenue lines in the structure's order, adding up to the revenue for every reader, as the periodic report's does | `reports.SummaryOf`, `ItemTotals` | `RecordAVatRefundOrSaleRevenueTest.theSummaryKeepsRevenueCategoriesApartAndTheyAddUpToTheRevenueForEveryReader` |
| Removing an approved sale takes it out of the revenue | `entries.Routes.delete` | `RecordAVatRefundOrSaleRevenueTest.removingAnApprovedSaleTakesItOutOfTheRevenue` |
| The entries list holds revenue with its status; an entry shows only to whoever sees its table (BR-31) | `entries.Listed`, `entries.facts.seenAmong` | `SubmitAnEntryForApprovalTest.moneyInATableReadByItsIdIsLeftToWhoeverHasThatTableTickedAndWhoeverManagesUsers`, `KeepCapitalAsTablesTest.anEntryIsNamedByItsTableAndItsItemAndByOneNameWhenTheyAreTheSame`, `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| redix-app #83: an entry on the list carries its description, the account it was paid from or reached and, for an expense, its payment method, which the app's shared text holds | `entries.Row`, `entries.facts.row` | `SubmitAnEntryForApprovalTest.row201AnOpenedEntryReadsItselfByItsId`, `SubmitAnEntryForApprovalTest.row201SomeoneElsesDraftAndAnEntryThatDoesNotExistAreNotFound`, `EditOrDeleteAnUnapprovedEntryTest.aListRowCarriesItsNotesAccountAndPaymentMethod`, `EditOrDeleteAnUnapprovedEntryTest.theListGivesTheNewestAsManyAsAskedAndEveryOneWhenNotAsked` |
| A waiting revenue entry is deleted with everything it holds | `entries.removeRows` | `RecordAVatRefundOrSaleRevenueTest.aWaitingRevenueEntryIsDeleted` |
| The revenue list and the sales invoice are gone | `entries.Map` | `RecordAVatRefundOrSaleRevenueTest.theRevenueListAndTheSalesInvoiceAreGone` |
| AC-32.1, D19: the statement lists approved purchases with their supplier and what was bought | `entries.VatQuarters` | `BuildTheVatStatementForAPeriodTest.theStatementListsTheApprovedPurchasesPerQuarter` |
| AC-32.2: a custom period across quarters has a section per quarter | `entries.VatQuarters` | `BuildTheVatStatementForAPeriodTest.theStatementListsTheApprovedPurchasesPerQuarter` |
| Revenue takes its item as the table list offers it: an item of a disabled category answers `unknownItem` | `structure.Offers` | `RecordAVatRefundOrSaleRevenueTest.addEntryOffersRevenueTablesOnlyToWhoeverRecordsRevenue`, `RecordAVatRefundOrSaleRevenueTest.anItemOfADisabledCategoryTakesNoRevenue` |
| AC-28.1: a VAT refund is plain revenue, raising revenue and the surplus; it has no quarter, so no difference with a quarter's VAT is shown (redix-api #96 D23) | `accounts.FiguresOf` | `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |
| FR-32, FR-47: the VAT statement is its workbook, for the period asked, a sheet per quarter in Excel's own look, each approved purchase with its supplier's VAT number, and its VAT and its amount before VAT formulas on its total at the configured rate; a period ending before it starts answers `invalidPeriod` (redix-api #96 D5, D18, D19) | `reports.Routes.vatWorkbook`, `reports.vatWorkbookOf` | `reports.ExportTheVatStatementToExcelAndPdfTest.theVatWorkbookIsInExcelsOwnLookCalibri11WithNoPageSetup, `BuildTheVatStatementForAPeriodTest.aPurchaseWithNoSupplierIsOnTheVatStatementWithNoPartyAndNoVatNumber` |
| Findings row 522 (the owner, 12 Dec 2026): the VAT statement's file asks `SeeVat` beside `DownloadVatStatement`, as the screen it is taken from does | `reports.Map`, `access.Gate.Holding` | `BuildTheVatStatementForAPeriodTest.theVatStatementsFileAsksSeeVatBesideDownloadVatStatement` |
| BR-17, AC-32.3: a bill declared in a later quarter, and the exceptions list. **Retired 7 Nov 2026:** a bill is in the quarter of its date and there is no exceptions list; the workbook works the VAT out of every total, whatever its party's number, and the accountant clears a row a seller charged none on (the owner, redix-api #96 D18 to D20) | - | - |
| FR-42, AC-42.1: the sales invoice. **Retired 8 Nov 2026:** the Revenue screen and the sales invoice were removed completely (the owner) | - | - |

The workbook's formula and its rate are proved by `ExportTheVatStatementToExcelAndPdfTest.theVatWorkbookWorksVatOutOfEachTotalAtTheConfiguredRate` (UC-053).
