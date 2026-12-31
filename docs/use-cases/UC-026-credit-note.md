[Documentation](../README.md) › UC-026

# UC-026: Record a credit note or a deduction

**What it is for:** recording money coming back as a negative entry.
**Who uses it:** whoever holds `RecordEntries` in the project, which is Finance and Field.
**Issue:** redix-api #43; the app side is redix-app #44. Simplified by redix-api #96 "Simple expense", and by redix-api #119, whose D4 made a credit note a plain minus row.

## How it fits together

**A credit note**, a مرتجع (BR-18), is a purchase that sets its table's minus column on: «مرتجع» ticked, or «سحب مبلغ» where the table asks the movement type (findings row 517). It is typed as a plain amount and kept as a negative `entries.amount`: its own row, as in the owner's statement, so anything that adds up totals, an item total or the VAT statement, takes it away by itself. It names no bill (the owner, 12 Nov 2026, redix-api #119 D4), so nothing caps it by what a bill counted, and it is approved like any entry, alone, whatever its supplier's bills stand at. The workbook prints its row negative in `#,##0.00;(#,##0.00)`, as his original statement does.

**A deduction** (FR-14) is the same: money taken out of an expense's table. It says why in its description, where its table ticks one (D14), and its negative amount reduces the item total.

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/entries` | `ReadProject` at the route; `entries.Record` then asks the kind's own, `RecordEntries` for a purchase (`entries.recordedWith`) | Takes `movement` `minus` and a plain `amount`. Answers `invalidAmount` for an amount not above zero, and `requiredColumnMissing` on sending with no movement type where the table requires it (redix-api #211 D2); a deduction needs no description (#211 R14) |

## Rules

The tests are in redix-api-automation, `redixapi.RecordACreditNoteOrADeductionTest` most of them.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| AC-14.2, D4: a credit note is a negative total of its own that takes from the item | `entries.Request.Counted` | `RecordACreditNoteOrADeductionTest.aCreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem`, `RecordACreditNoteOrADeductionTest.aCreditNoteIsTypedAsAPlainAmountAboveZero` |
| A purchase counts below zero when it sets its table's minus column on: «مرتجع» ticked, or «سحب مبلغ» where the table asks the movement type (findings row 517); a movement type naming neither is refused | `entries.Request.Counted` | `MinusColumnsTest.aToggleTickedTurnsTheAmountBelowZero`, `RecordACreditNoteOrADeductionTest.theMovementTypeDecidesTheTotalsDirection`, `RecordAPurchaseExpenseTest.aMovementTypeThatNamesNeitherAddedNorTakenOutIsRefused` |
| A list's choice moves no amount (redix-api #193 R49) | `structure.Column.Accepts` | `ManageColumnsTest.aChoiceOfAListMovesNoAmount` |
| The sign of the choice taken decides the total's direction. **Retired by redix-api #193 R49**, read the two rows above | | |
| D4: a credit note needs no bill and is held to no bill's total | `entries.refusalOfTyped` | `RecordACreditNoteOrADeductionTest.aCreditNoteNeedsNoBillAndIsNotHeldToWhatAnyBillCounted`, `RecordACreditNoteOrADeductionTest.aCreditNoteIsApprovedAloneWhereverItsBillStands`, `RecordACreditNoteOrADeductionTest.whatACreditNoteCouldReturnIsNoLongerAsked` |
| D4: a credit note is approved alone, wherever its bill stands | `entries.Routes.approve` | `RecordACreditNoteOrADeductionTest.aCreditNoteNeedsNoBillAndIsNotHeldToWhatAnyBillCounted`, `RecordACreditNoteOrADeductionTest.aCreditNoteIsApprovedAloneWhereverItsBillStands`, `RecordACreditNoteOrADeductionTest.whatACreditNoteCouldReturnIsNoLongerAsked` |
| D4: what a credit note could return is no longer asked | No route | `RecordACreditNoteOrADeductionTest.aCreditNoteNeedsNoBillAndIsNotHeldToWhatAnyBillCounted`, `RecordACreditNoteOrADeductionTest.aCreditNoteIsApprovedAloneWhereverItsBillStands`, `RecordACreditNoteOrADeductionTest.whatACreditNoteCouldReturnIsNoLongerAsked` |
| A credit note is typed as a plain amount | `entries.refusalOfTyped` | `RecordACreditNoteOrADeductionTest.aCreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem`, `RecordACreditNoteOrADeductionTest.aCreditNoteIsTypedAsAPlainAmountAboveZero` |
| AC-14.1: a deduction of 136 reduces the item total | `entries.Request.Counted` | `RecordACreditNoteOrADeductionTest.aDeductionOf136ReducesTheItemTotal` |
| AC-04.1: a finished project records no credit note | `access.Gate.Changes` | `RecordACreditNoteOrADeductionTest.aFinishedProjectRecordsNoCreditNote` |

D14, a deduction saying why in its description, was retired on 11 Dec 2026 (redix-api #211 R14, D5): a deduction is recorded with or without one. The checks that went with the bill, `creditNoteNeedsOriginal`, `unknownOriginalInvoice`, `creditNoteAboveOriginal` and `originalNotApproved`, are recorded in redix-api #107 "Review every validation: decide which checks stay".
