[Documentation](../README.md) › UC-027

# UC-027: Record a contractor payment

**What it is for:** paying a contractor against a contract and keeping its remaining right.
**Who uses it:** whoever holds `RecordEntries` in the project, which is Finance and Field.
**Issue:** redix-api #44; the app side is redix-app #45. Simplified by redix-api #96 "Simple expense".

## How it fits together

A payment is a row in `Entries` of kind `ContractorPayment`, one in `ExpenseDetails` and one in `ContractorPaymentDetails`. The contract says the item and the contractor. It goes under the item's general subgroup: its contract is its table on the item's sheet, so it names no subgroup (redix-app #84, R11).

Both kinds of expense share `EntryRequest` and `EntryRecording`: the payment method, the account (`ChargeAnyAccount` and `AccountCustodians`, BRS open question 4), the file, the columns of its set, and how an entry reaches the ledger with its history rows. A payment is asked the columns of its item's contracts' set, and a purchase those of its tables' set (redix-api #193 R11); a payment is never asked the supplier, which is its contract's contractor.

**`ContractMoney` is the one owner of what a contract holds.** `Paid` is the approved payments inside it, and `Pending` the ones waiting, each by `Entries.Amount`, so a deduction takes away (AC-14.1). A payment outside the contract is neither (AC-13.1), and a draft or a rejected one is neither. BR-10 says only the approved counts, so that is what `Paid`, `Remaining` and the contract's overrun read.

**The alert while entering looks further.** `ContractorPaymentView` answers the remaining with everything paid or waiting, and this payment if inside. Otherwise two pending payments could overrun a contract with nobody told. Going beyond the value is saved, with the alert (AC-07.1). An open-value contract has no remaining and no alert (AC-07.2).

**The receipt is optional** (D16), for a draft and a sent payment alike, and is linked as the payment's receipt when there is one. A payment has no tax invoice and writes no `Invoices` row.

**A deduction** is a negative amount (FR-14). No money moved, so it has no receipt, and it says why in its notes (D14).

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/entries` | `RecordEntries`, through the contract's table on offer (redix-api #110) | Records a payment as a draft, or sent, from `{ id, itemId, tableId, isOutsideContract, amount, date, accountId, paymentMethodId, description, columnValues, attachmentId, submit }`, the table being the contract. Answers what the contract stands at with it |
| `GET /projects/{id}/contracts` | `ReadProject` | Answers real `paid`, `pending`, `remaining` and `isOverrun`, and `itemId` for the entry form |

## Tables

`ContractorPaymentDetails`, as the database design has it.

## Rules

The tests are Go's, in `internal/entries/contract_payments_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R11: a payment goes under its item's general subgroup, even when the item has named ones | `entries.keepExpense` | `TestUC027_R11_D16_APaymentGoesUnderItsItemsGeneralTableAndItsFileIfAnyIsAReceiptOfItsOwn` |
| AC-07.1: a real 30,000 leaves 4,000, and 5,000 more is saved with an alert and (1,000) | `ContractMoney`, `contracts.Remaining`, `IsOverrunBy` | `TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits` |
| AC-07.2: an open-value contract only adds up | `Contract` | `TestAC07_2_AC31_1_AnOpenValueContractAddsUpWithNothingRemainingAndAValuedOneLeavesItsValueLessWhatWasPaid` |
| BR-10: only an approved payment is paid; a pending one waits beside it | `ContractMoney` | `TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits`, `TestBR10_ADraftAndARejectedPaymentCountForNothing` |
| The alert counts what waits | `entries.contractForm.answer` | `TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits` |
| AC-13.1: outside the contract it enters the item total and leaves the remaining | `ContractMoney` | `TestAC13_1_R129_R1_APaymentOutsideTheContractEntersTheItemsTotalLeavesTheRemainingAndPrintsItsPlace` |
| AC-14.1: a deduction of 136 reduces the item total and the paid | `entries.amountOf` | `TestAC14_1_D14_ADeductionTakesFromThePaidAndTheItemsTotalAndSaysWhyInItsNotes` |
| D14: a deduction says why in its notes | `entries.refusal` | `TestAC14_1_D14_ADeductionTakesFromThePaidAndTheItemsTotalAndSaysWhyInItsNotes` |
| D16: a payment is sent with no receipt | `entries.Routes.record` | `TestUC027_R11_D16_APaymentGoesUnderItsItemsGeneralTableAndItsFileIfAnyIsAReceiptOfItsOwn` |
| A receipt is linked as a receipt; a file already on an entry is refused | `EntryRecording` | `TestUC027_R11_D16_APaymentGoesUnderItsItemsGeneralTableAndItsFileIfAnyIsAReceiptOfItsOwn` |
| AC-38.1: an item that takes no contractor payments | `structure.Offers` | `TestUC027_NFR04_AC38_1_AC04_1_APaymentThatCannotBeKeptIsRefusedSayingWhy` |
| Open question 4: only what the user may charge | `entries.refusal` | `TestUC027_NFR04_AC38_1_AC04_1_APaymentThatCannotBeKeptIsRefusedSayingWhy` |
| FR-41: its contracts' set's columns, and never a purchase's | `entries.askedIn` | `TestFR41_R129_R3_APaymentIsAskedItsColumnsAndNothingOnlyAPurchaseHasAndAPurchaseNothingOnlyAPaymentHas` |
| What was typed; a disabled contract; a finished project; the History table; an id sent twice | `EntryRecording`, `ProjectChanges` | `TestUC027_NFR04_AC38_1_AC04_1_APaymentThatCannotBeKeptIsRefusedSayingWhy`, `TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits`, `TestAC16_3_APaymentSentAgainLandsOnce` |
| Editing a waiting payment counts it once, keeps the contract's other waiting payments, and answers 200 | `contracts.MoneyOf` (`leftOut`), `entries.contractForm.answer` | `TestUC027_EditingAWaitingPaymentCountsItOnceKeepsTheOthersAndAnswersOk` |
| FR-12: a contractor payment goes on its contract, which answers what is paid and what remains with it, an overrun alerted and still saved; its receipt is optional (redix-api #96 D16) | `contracts.StandingOf` | `TestAC07_1_BR10_FR12_FR21_APaymentIsPaidOnceApprovedAndOneThatOverrunsIsSavedWithAnAlertCountingWhatWaits`, `TestUC027_R11_D16_APaymentGoesUnderItsItemsGeneralTableAndItsFileIfAnyIsAReceiptOfItsOwn` |
