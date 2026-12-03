[Documentation](../README.md) › UC-026

# UC-026: Record a credit note or a deduction

**What it is for:** recording money coming back as a negative entry.
**Who uses it:** whoever holds `RecordEntries` in the project, which is Finance and Field.
**Issue:** redix-api #43; the app side is redix-app #44. Simplified by redix-api #96 "Simple expense", and by redix-api #119, whose D4 made a credit note a plain minus row.

## How it fits together

**A credit note**, a مرتجع (BR-18), is a purchase whose choice carries −, such as «مرتجع» of «نوع القيد» (redix-api #129): a column of its item's set offers one of the project's lists, whose choices have signs, and the sign of the choice taken decides the total's direction (redix-api #193 R9). It is typed as a plain amount and kept as a negative `Entries.Amount`: its own row, as in the owner's statement, so anything that adds up totals, an item total or the VAT statement, takes it away by itself. It names no bill (the owner, 12 Nov 2026, redix-api #119 D4), so nothing caps it by what a bill counted, and it is approved like any entry, alone, whatever its supplier's bills stand at. The workbook prints its row negative in `#,##0.00;(#,##0.00)`, as his original statement does.

**A deduction** (FR-14) is a negative amount typed as it is. It says why in its description (D14), and `Entries.Amount` carries the negative, which reduces the item total.

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/entries` | `RecordEntries` | Takes the id of «مرتجع» in `columnValues`, under its column's key, and a plain `amount`, or a negative `amount` for a deduction. Answers `invalidAmount` for a credit note typed negative, `invalidColumnValue` for a choice not of the list, and `deductionNeedsNotes` |

## Rules

Tests are in `internal/entries/credit_note_test.go`, beside `simple_expense_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| AC-14.2, D4: a credit note is a negative total of its own that takes from the item | `entries.amountOf` | `TestAC14_2_D4_ACreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem` |
| «نوع القيد» is a column like any other, offering a list of the project's own, «شراء» (+) and «مرتجع» (−) (redix-api #129, #193 R9) | `structure.ChosenIn` | `TestR193_R9_NawAlQaydIsAColumnOfAListOfShiraPlusAndMurtajaMinus` |
| The sign of the choice taken decides the total's direction; no choice counts it as typed; a choice not of the list is refused (redix-api #129) | `structure.ChosenIn`, `structure.Column.Accepts` | `TestR129_TheSignOfTheChoiceDecidesTheTotalsDirectionAndAChoiceNotOfTheListIsRefused` |
| D4: a credit note needs no bill and is held to no bill's total | `entries.refusalOfTyped` | `TestD4_ACreditNoteNeedsNoBillIsHeldToNoneAndIsApprovedAlone` |
| D4: a credit note is approved alone, wherever its bill stands | `entries.Routes.approve` | `TestD4_ACreditNoteNeedsNoBillIsHeldToNoneAndIsApprovedAlone` |
| D4: what a credit note could return is no longer asked | No route | `TestD4_ACreditNoteNeedsNoBillIsHeldToNoneAndIsApprovedAlone` |
| A credit note is typed as a plain amount | `entries.refusalOfTyped` | `TestAC14_2_D4_ACreditNoteIsANegativeTotalOfItsOwnThatTakesFromTheItem` |
| AC-14.1: a deduction of 136 reduces the item total and says why in its description | `EntryRecording` | `TestAC14_1_ADeductionOf136ReducesTheItemTotalAndSaysWhy` |
| AC-04.1: a finished project records no credit note | `ProjectChanges` | `TestAC04_1_AFinishedProjectRecordsNoCreditNote` |

D14, a deduction saying why in its description, is proved in `TestD14_ADeductionSaysWhyInItsDescription`. The checks that went with the bill, `creditNoteNeedsOriginal`, `unknownOriginalInvoice`, `creditNoteAboveOriginal` and `originalNotApproved`, are recorded in redix-api #107 "Review every validation: decide which checks stay".
