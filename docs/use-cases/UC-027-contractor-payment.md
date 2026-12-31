[Documentation](../README.md) › UC-027

# UC-027: Record a contractor payment

**What it is for:** paying against a contract and keeping its remaining right.
**Who uses it:** whoever holds `RecordEntries` in the project, which is Finance and Field.
**Issue:** redix-api #44; the app side is redix-app #45. Simplified by redix-api #96 "Simple expense".

## How it fits together

A payment is a row in `entries` of kind `ContractorPayment` and one in `entry_tables`, whose table is the contract and which says whether the payment is outside it (redix-api #193 R24). The contract says the item; it names no contractor (redix-api #197).

Both kinds of expense share `entries.Request` and `entries.Record`: the payment method, the account (`ChargeAnyAccount` and `AccountCustodians`, BRS open question 4), the file, the project's columns its table ticks, and how an entry reaches the ledger with its history rows. Each is asked the columns of its own table's set (redix-api #193 R23); a payment is never asked the supplier, and carries none, even when its table ticks the supplier column (redix-api #197 D1): supplier statements and VAT do not count it.

**`contracts.MoneyOf` is the one owner of what a contract holds.** `Paid` is the approved payments inside it, and `Pending` the ones waiting, each by `entries.amount`, so a deduction takes away (AC-14.1). A payment outside the contract is neither (AC-13.1), and a draft or a rejected one is neither. BR-10 says only the approved counts, so that is what `Paid`, `Remaining` and the contract's overrun read.

**The alert while entering looks further.** `entries.paymentView` answers the remaining with everything paid or waiting, and this payment if inside. Otherwise, two pending payments could overrun a contract with nobody told. Going beyond the value is saved, with the alert (AC-07.1). A contract with no value has no remaining and no alert (AC-07.2).

**The receipt is optional** (D16), for a draft and a sent payment alike, and is linked as the payment's receipt when there is one. A payment has no tax invoice and writes no `Invoices` row.

**A deduction** is a payment whose movement type is «سحب مبلغ» (FR-14, redix-api findings row 517 R3). No money moved, so it has no receipt, and it needs no description: a table that wants one marks the description required (redix-api #211 R14).

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/entries` | `ReadProject` at the route; `entries.Record` then asks the kind's own, `RecordEntries` for a contractor payment, through the contract's table on offer (redix-api #110, `entries.recordedWith`) | Records a payment as a draft, or sent, from `{ id, itemId, tableId, isOutsideContract, amount, date, accountId, paymentMethodId, description, columnValues, attachmentId, submit }`, the table being the contract. Answers what the contract stands at with it |
| `GET /projects/{id}/contracts` | `SeeContracts` | Answers real `paid`, `pending`, `remaining` and `isOverrun`, and `itemId` for the entry form |

## Tables

`entries`, its contract's table its row of `entry_tables`, with `entry_accounts`, `entry_payment_methods` and `entry_attachments`, as [the database](../database.md) has them; «خارج العقد» is a value of `entries.column_values`.

## Rules

The tests are in redix-api-automation, `redixapi.RecordAContractorPaymentTest` most of them.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R24: a payment is in its contract's table, even when the item has others | `entries.Record` | `RecordAContractorPaymentTest.aPaymentGoesIntoItsContractsTableEvenWhenTheItemHasOthers`, `RecordAContractorPaymentTest.aPaymentIsSentWithNoReceipt`, `RecordAContractorPaymentTest.theReceiptIsLinkedAsAReceiptAndAFileAlreadyOnAnEntryIsRefused` |
| AC-07.1: a real 30,000 leaves 4,000, and 5,000 more is saved with an alert and (1,000) | `contracts.MoneyOf`, `contracts.Remaining`, `contracts.Overrun` | `RecordAContractorPaymentTest.recordingAPaymentAnswersHowTheContractStandsOnceItIsCounted`, `RecordAContractorPaymentTest.thePaymentsOfA34000ContractLeaveItsRemainingAndOneMoreOverrunsItWithAnAlertAndIsSaved` |
| AC-07.2: a contract with no value only adds up | `contracts.HasNoValue` | `RecordAContractorPaymentTest.aContractWithNoValueAddsUpWithNoRemainingAndNoAlert`, `ManageContractsTest.aContractWithNoValueAddsUpWithNoRemainingAndNoAlert` |
| BR-10: only an approved payment is paid; a pending one waits beside it | `contracts.MoneyOf` | `RecordAContractorPaymentTest.recordingAPaymentAnswersHowTheContractStandsOnceItIsCounted`, `RecordAContractorPaymentTest.thePaymentsOfA34000ContractLeaveItsRemainingAndOneMoreOverrunsItWithAnAlertAndIsSaved`, `RecordAContractorPaymentTest.aDraftAndARejectedPaymentCountForNothing` |
| The alert counts what waits | `entries.table.answer` | `RecordAContractorPaymentTest.recordingAPaymentAnswersHowTheContractStandsOnceItIsCounted`, `RecordAContractorPaymentTest.thePaymentsOfA34000ContractLeaveItsRemainingAndOneMoreOverrunsItWithAnAlertAndIsSaved` |
| AC-13.1: outside the contract it enters the item total and leaves the remaining | `contracts.MoneyOf` | `RecordAContractorPaymentTest.theItemReportAndItsWorkbookPrintEachPaymentsPlaceInTheContract`, `RecordAContractorPaymentTest.aPaymentOutsideTheContractEntersTheItemTotalAndLeavesTheRemainingAlone` |
| AC-14.1: a deduction of 136 reduces the item total and the paid | `entries.Request.Counted` | `RecordAContractorPaymentTest.aDeductionOf136ReducesTheItemTotalAndThePaidOnTheContract` |
| D14 (a deduction says why in its notes): **retired** 11 Dec 2026, redix-api #211 R14, D5; read UC-013 | | |
| redix-api #197 R3, D1: a payment into a contract's table carries no supplier, even where the table ticks «المورد», and Add entry does not ask it | `structure.TableKind.NotAsked`, read by `entries.askedIn` | `RecordAContractorPaymentTest.aPaymentIntoAContractTableCarriesNoSupplierEvenWhenTheTableTicksIt`, `redixweb.ContractsTest.addEntryOnAContractAsksNoSupplierEvenWhenItsTableTicksTheSupplier` |
| redix-api #197 R3: a payment into a contract is not a purchase, so the VAT statement does not list it. **Retired 28 Dec 2026:** an approved payment into a contract is on the VAT statement beside the purchases (the owner, redix-app #113); read UC-047's row for it | - | - |
| D16: a payment is sent with no receipt | `entries.Routes.record` | `RecordAContractorPaymentTest.aPaymentGoesIntoItsContractsTableEvenWhenTheItemHasOthers`, `RecordAContractorPaymentTest.aPaymentIsSentWithNoReceipt`, `RecordAContractorPaymentTest.theReceiptIsLinkedAsAReceiptAndAFileAlreadyOnAnEntryIsRefused` |
| A receipt is linked as a receipt; a file already on an entry is refused | `entries.fileOnAnotherEntry` | `RecordAContractorPaymentTest.aPaymentGoesIntoItsContractsTableEvenWhenTheItemHasOthers`, `RecordAContractorPaymentTest.aPaymentIsSentWithNoReceipt`, `RecordAContractorPaymentTest.theReceiptIsLinkedAsAReceiptAndAFileAlreadyOnAnEntryIsRefused` |
| AC-38.1: an item that takes no contractor payments | `structure.Offers` | `RecordAContractorPaymentTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAContractorPaymentTest.anEmptyIdIsRefused`, `RecordAContractorPaymentTest.openQuestion4FieldChargesAnAccountTheyHoldAndNoOther`, `RecordAContractorPaymentTest.aDisabledContractOrOneOfAnotherProjectIsRefused`, `RecordAContractorPaymentTest.aContractWhoseItemIsDisabledTakesNoPayment`, `RecordAContractorPaymentTest.aFinishedProjectRecordsNoPayment` |
| Open question 4: only what the user may charge | `entries.refusal` | `RecordAContractorPaymentTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAContractorPaymentTest.anEmptyIdIsRefused`, `RecordAContractorPaymentTest.openQuestion4FieldChargesAnAccountTheyHoldAndNoOther`, `RecordAContractorPaymentTest.aDisabledContractOrOneOfAnotherProjectIsRefused`, `RecordAContractorPaymentTest.aContractWhoseItemIsDisabledTakesNoPayment`, `RecordAContractorPaymentTest.aFinishedProjectRecordsNoPayment` |
| FR-41: its contracts' set's columns, and never a purchase's | `entries.askedIn` | `RecordAContractorPaymentTest.aRequiredCustomColumnIsAskedOfAPaymentWhenSending`, `RecordAContractorPaymentTest.whatOnlyAPurchaseHoldsIsNeverAskedOfAPayment` |
| What was typed; a disabled contract; a finished project; the History table; an id sent twice | `entries.Record`, `access.Gate.Changes` | `RecordAContractorPaymentTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAContractorPaymentTest.anEmptyIdIsRefused`, `RecordAContractorPaymentTest.openQuestion4FieldChargesAnAccountTheyHoldAndNoOther`, `RecordAContractorPaymentTest.aDisabledContractOrOneOfAnotherProjectIsRefused`, `RecordAContractorPaymentTest.aContractWhoseItemIsDisabledTakesNoPayment`, `RecordAContractorPaymentTest.aFinishedProjectRecordsNoPayment`, `RecordAContractorPaymentTest.recordingAPaymentAnswersHowTheContractStandsOnceItIsCounted`, `RecordAContractorPaymentTest.thePaymentsOfA34000ContractLeaveItsRemainingAndOneMoreOverrunsItWithAnAlertAndIsSaved`, `RecordAContractorPaymentTest.aPaymentSentAgainLandsOnce`, `AcceptOfflineUploadsExactlyOnceTest.aPaymentSentAgainLandsOnce` |
| Editing a waiting payment counts it once, keeps the contract's other waiting payments, and answers 200 | `contracts.MoneyOf` (`leftOut`), `entries.table.answer` | `RecordAContractorPaymentTest.editingAWaitingPaymentCountsItOnceKeepsTheOthersAndAnswersOk` |
| FR-12: a contractor payment goes on its contract, which answers what is paid and what remains with it, an overrun alerted and still saved; its receipt is optional (redix-api #96 D16) | `contracts.StandingOf` | `RecordAContractorPaymentTest.recordingAPaymentAnswersHowTheContractStandsOnceItIsCounted`, `RecordAContractorPaymentTest.thePaymentsOfA34000ContractLeaveItsRemainingAndOneMoreOverrunsItWithAnAlertAndIsSaved`, `RecordAContractorPaymentTest.aPaymentGoesIntoItsContractsTableEvenWhenTheItemHasOthers`, `RecordAContractorPaymentTest.aPaymentIsSentWithNoReceipt`, `RecordAContractorPaymentTest.theReceiptIsLinkedAsAReceiptAndAFileAlreadyOnAnEntryIsRefused` |
