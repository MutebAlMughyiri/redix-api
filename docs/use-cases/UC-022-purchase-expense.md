[Documentation](../README.md) › UC-022

# UC-022: Record a purchase expense

**What it is for:** saving a purchase as what was paid: its item, date, total, account and method, its supplier when it names one, with its file when there is one. This is the first time money enters the ledger.
**Who uses it:** whoever holds `RecordEntries` in the project, which is Finance and Field.
**Issue:** redix-api #40; the app side is redix-app #41. Simplified by redix-api #96 "Simple expense".

## How it fits together

Every movement of money is one row in `Entries`, with a `Kind`; the table it is in is its row of `entry_tables` (redix-api #193 R23). A purchase is a row in `entries`, one in `entry_tables`, one in `entry_attachments` for its file when it has one, and one each in `entry_accounts`, `entry_payment_methods` and `entry_suppliers` for what it names of them (redix-api #193 R8). The later entries build on these tables.

An expense is its total on its one date (redix-api #96, D10, D11). `entries.amount` is the total, `entries.entry_date` its date, and both are what every report goes by. The total is the amount typed, and is never worked out from other columns (BR-01, redix-api #193 R17). What else it is asked comes from the columns of its table's set ([UC-013](UC-013-item-columns.md), R15): the description, the supplier, the payment method and the file when the set has a column holding them, each kept in its own place, and any other value under its column's key in `entries.column_values`. The date, the movement type, the account and the amount are always asked (R47, R60); every other column is required only when the set says so, and only on sending.

A new expense writes no `Invoices` row (D11). That table keeps only the number of a bill entered before 7 November 2026, which the credit note's list of bills still shows (UC-026).

The file is optional, for a draft and a sent expense alike (D3, D16). A file can be put on later, and only the file changes (UC-039, D15). An expense's «سحب مبلغ» is a deduction and says why in its description, where its table's set holds one (D14, redix-api #193 R48).

The id is made on the phone (the database design's principle 4, AC-16.3), so an offline entry has one before it reaches the server. An id already used saves nothing new. UC-029 "Accept offline uploads exactly once" builds on that.

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/entries` | `RecordEntries`, through the table on offer (redix-api #110) | Records a draft, or with `submit` one pending approval, from `{ id, itemId, tableId, supplierId, date, movement, amount, accountId, paymentMethodId, description, columnValues, attachmentId, submit }`; `movement` is `plus` or `minus`, and `amount` above zero (redix-api #193 R47, R48); `supplierId`, `accountId` and `paymentMethodId` left out name none, and `columnValues` holds the set's other values, each under its column's key |
| `GET /projects/{id}/suppliers/search` | `ReadProject` | Puts what the caller used most first, and answers `timesUsed` |

Its refusals are in the endpoint's Swagger summary. Each names a word the app shows.

## Tables

`entries`, `expense_details`, `entry_accounts`, `entry_payment_methods`, `entry_suppliers` and `entry_attachments`, as the database design has them. Submitting here sets the status and writes the History table's `Submit`; UC-028 "Submit an entry for approval" adds the decision's row and the notification.

## Rules

The tests are Go's, in `internal/entries/expenses_test.go` and `internal/entries/simple_expense_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| redix-app #109 R5: an expense goes only through an account its payment method pays from, otherwise `accountNotForMethod` (400), checked after `accountNotOffered` | `entries.refusalOfPayment` | `settings_test.TestR5_AnExpenseGoesOnlyThroughAnAccountItsMethodPaysFrom` |
| AC-1: an expense is sent with its item, supplier, date, total, account and method, and no file | `entries.Routes.save` | `TestAC1_AnExpenseIsSentWithItsItemDateTotalAccountAndMethodAndNoFile` |
| D10: an expense is its total on its one date | `entries.Routes.save` | `TestUC022_D10_FR21_AnExpenseIsItsTotalOnItsOneDateWithTheIdThePhoneMadeAndTheHistorySaysWho` |
| D11: a new expense writes no invoice row, and a draft with no file is sent later with none | `entries.Routes.save` | `TestD11_ADraftWithNoFileIsSentLaterWithNone`; no invoice row can be written since migration 00024 dropped the table |
| D14: a deduction says why in its description | `entries.refusal` | `RecordAPurchaseExpenseTest.aDeductionSaysWhyInItsNotes` |
| BR-01, FR-08, R17: a purchase's total is the amount typed, and is never worked out from other columns | `entries.amountOf` | `TestBR01_FR08_R193_R17_APurchasesTotalIsTheAmountTypedAndThePriceAndTheQuantityAreKeptAsTyped` |
| A price and a quantity are columns of a set like any other, kept as typed; a value for a column the set has not is refused `unknownColumn` (redix-api #129, R2, R5; #193 R17) | `entries.Record`, `entries.refusalOfColumns` | `TestBR01_FR08_R193_R17_APurchasesTotalIsTheAmountTypedAndThePriceAndTheQuantityAreKeptAsTyped`, `RecordAPurchaseExpenseTest.anAmountThatIsNothingBelowZeroTooBigOrOfMoreThanTwoDecimalsIsRefused`, `RecordAPurchaseExpenseTest.everyValueAColumnCannotHoldIsRefusedNamingIt`, `RecordAPurchaseExpenseTest.anEntryIsDatedFromItsProjectsFirstDayToItsToday`, `RecordAPurchaseExpenseTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAPurchaseExpenseTest.aDeductionSaysWhyInItsNotes` |
| D1: an entry has one description, «الوصف», when its set has a column holding it (the owner, 13 Nov 2026, redix-api #129; #193 R8) | `entries.Request.description` | `TestUC022_D10_FR21_AnExpenseIsItsTotalOnItsOneDateWithTheIdThePhoneMadeAndTheHistorySaysWho` |
| The supplier is optional: a purchase with none is sent and holds no supplier row; one that names a supplier keeps it (the owner, 13 Nov 2026, redix-api #129) | `entries.refusalOfSupplier` | `TestBR19_FR44_R129_TheSupplierIsOptionalAndOfTheRegisterAndAWaitingOneIsItsAddersAlone`, `BuildTheVatStatementForAPeriodTest.aPurchaseWithNoSupplierIsOnTheVatStatementWithNoPartyAndNoVatNumber` |
| BR-12: a date inside the project's period and not after its today, counted in the project's time zone, Asia/Riyadh until its manager chooses another (redix-app #107) | `entries.isAcceptableDate`, `zones.Today` | `RecordAPurchaseExpenseTest.anAmountThatIsNothingBelowZeroTooBigOrOfMoreThanTwoDecimalsIsRefused`, `RecordAPurchaseExpenseTest.everyValueAColumnCannotHoldIsRefusedNamingIt`, `RecordAPurchaseExpenseTest.anEntryIsDatedFromItsProjectsFirstDayToItsToday`, `RecordAPurchaseExpenseTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAPurchaseExpenseTest.aDeductionSaysWhyInItsNotes`, `entries_test.RecordAPurchaseExpenseTest.anEntrysTodayIsItsProjectsTodayInItsZone`, `zones.TestBR12_AProjectsTodayIsTheServersClockInItsZone` |
| BR-19: a supplier named is from the register, never free text | `suppliers.Routes.search` | `TestBR19_FR44_R129_TheSupplierIsOptionalAndOfTheRegisterAndAWaitingOneIsItsAddersAlone` |
| Open question 4: Field charges only what they hold; `ChargeAnyAccount` lets Finance charge any active account | `accounts.ListOf` | `RecordAPurchaseExpenseTest.someoneWhoIsNotItsCustodianCannotChargeACustody`, `RecordAPurchaseExpenseTest.openQuestion4FieldChargesAnAccountTheyAreACustodianOf`, `RecordAPurchaseExpenseTest.openQuestion4FieldCannotChargeAnAccountTheyAreNotACustodianOf`, `RecordAPurchaseExpenseTest.chargeAnyAccountLetsFinanceChargeAnyActiveAccountAndNotADisabledOne`, `RecordAPurchaseExpenseTest.anAccountOfAnotherProjectIsRefused` |
| AC-38.1, AC-04.1: any table of an active item of expenses, until the project is finished | `structure.Offers`, `access.Gate.Changes` | `RecordAPurchaseExpenseTest.anExpenseGoesOnAnyTableOfItsItem`, `RecordAPurchaseExpenseTest.someoneWhoDoesNotRecordEntriesIsOfferedNoTable`, `RecordAPurchaseExpenseTest.anItemAndATableOfAnotherItemAreRefusedTogether`, `RecordAPurchaseExpenseTest.aFinishedProjectRecordsNoExpense`, `RecordAPurchaseExpenseTest.someoneOutsideTheProjectCannotRecordInIt`, `RecordAPurchaseExpenseTest.anItemThatTakesNoPurchasesOrIsDisabledOrOfAnotherProjectIsRefused`, `RecordAPurchaseExpenseTest.aFileOfAnotherProjectIsRefusedOnAnEntry`, `RecordAPurchaseExpenseTest.aDisabledPaymentMethodIsRefused` |
| AC-40.1: a disabled payment method is refused | `entries.refusalOfPayment` | `RecordAPurchaseExpenseTest.anExpenseGoesOnAnyTableOfItsItem`, `RecordAPurchaseExpenseTest.someoneWhoDoesNotRecordEntriesIsOfferedNoTable`, `RecordAPurchaseExpenseTest.anItemAndATableOfAnotherItemAreRefusedTogether`, `RecordAPurchaseExpenseTest.aFinishedProjectRecordsNoExpense`, `RecordAPurchaseExpenseTest.someoneOutsideTheProjectCannotRecordInIt`, `RecordAPurchaseExpenseTest.anItemThatTakesNoPurchasesOrIsDisabledOrOfAnotherProjectIsRefused`, `RecordAPurchaseExpenseTest.aFileOfAnotherProjectIsRefusedOnAnEntry`, `RecordAPurchaseExpenseTest.aDisabledPaymentMethodIsRefused` |
| FR-41, AC-41.1: a required column is asked when sending, of the items of its set only, and only what its kind of entry is asked | `entries.askedIn` | `TestFR41_AC41_1_BR21_R193_ARequiredColumnIsAskedOfTheItemsOfItsSetWhenSendingUntilItIsRemoved` |
| FR-41: values are stored with the entry, and must fit their column | `entries.refusalOfColumns`, `structure.Column.Accepts` | `TestFR41_AC41_1_BR21_R193_ARequiredColumnIsAskedOfTheItemsOfItsSetWhenSendingUntilItIsRemoved`, `TestFR41_R129_R5_AValueFitsItsColumnOrIsRefusedNamingIt`, `RecordAPurchaseExpenseTest.anAmountThatIsNothingBelowZeroTooBigOrOfMoreThanTwoDecimalsIsRefused`, `RecordAPurchaseExpenseTest.everyValueAColumnCannotHoldIsRefusedNamingIt`, `RecordAPurchaseExpenseTest.anEntryIsDatedFromItsProjectsFirstDayToItsToday`, `RecordAPurchaseExpenseTest.whatWasTypedIsRefusedWhenItCannotBeKept`, `RecordAPurchaseExpenseTest.aDeductionSaysWhyInItsNotes` |
| BR-21: a removed column is no longer asked | `entries.askedIn` | `TestFR41_AC41_1_BR21_R193_ARequiredColumnIsAskedOfTheItemsOfItsSetWhenSendingUntilItIsRemoved` |
| A file, when there is one, is linked to its entry as its invoice | `entries.Routes.save` | `AttachASharedFileToARecordedEntryTest._10eR5AnEntryWithAFileIsListedAndKeepsBothFilesAfterTheAttach`, `AttachASharedFileToARecordedEntryTest._10gR9TheEntrysPageCarriesEveryFileItHoldsTheOldestFirstEachWithItsRoleNameTypeAndDate` |
| BR-22: one file is on one expense | `EntryAttachments` | `RecordAPurchaseExpenseTest.theSameFileOnASecondExpenseIsRefused`, `RecordAPurchaseExpenseTest.theSameFileSentAgainIsTheSameFileAndIsRefused`, `RecordAPurchaseExpenseTest.aFileKeptAndOnNoEntryIsFreeToUse` |
| BR-33: nothing of another project | Each check | `RecordAPurchaseExpenseTest.anExpenseGoesOnAnyTableOfItsItem`, `RecordAPurchaseExpenseTest.someoneWhoDoesNotRecordEntriesIsOfferedNoTable`, `RecordAPurchaseExpenseTest.anItemAndATableOfAnotherItemAreRefusedTogether`, `RecordAPurchaseExpenseTest.aFinishedProjectRecordsNoExpense`, `RecordAPurchaseExpenseTest.someoneOutsideTheProjectCannotRecordInIt`, `RecordAPurchaseExpenseTest.anItemThatTakesNoPurchasesOrIsDisabledOrOfAnotherProjectIsRefused`, `RecordAPurchaseExpenseTest.aFileOfAnotherProjectIsRefusedOnAnEntry`, `RecordAPurchaseExpenseTest.aDisabledPaymentMethodIsRefused`, `RecordAPurchaseExpenseTest.someoneWhoIsNotItsCustodianCannotChargeACustody`, `RecordAPurchaseExpenseTest.openQuestion4FieldChargesAnAccountTheyAreACustodianOf`, `RecordAPurchaseExpenseTest.openQuestion4FieldCannotChargeAnAccountTheyAreNotACustodianOf`, `RecordAPurchaseExpenseTest.chargeAnyAccountLetsFinanceChargeAnyActiveAccountAndNotADisabledOne`, `RecordAPurchaseExpenseTest.anAccountOfAnotherProjectIsRefused` |
| AC-16.3: an id used twice saves once | `entries.Routes.record` | `RecordAPurchaseExpenseTest.anUploadSentAgainLandsOnceAndAnswersTheEntry`, `RecordAPurchaseExpenseTest.anIdSomeoneElseUsedIsRefusedAndTellsThemNothingOfIt` |
| FR-21: who recorded it and its total are in the History table | `history.Write`, one record per table | `TestUC022_D10_FR21_AnExpenseIsItsTotalOnItsOneDateWithTheIdThePhoneMadeAndTheHistorySaysWho` |
| AC-43.1: the caller's most used suppliers first | `suppliers.Routes.search` | `TestAC43_1_TheSupplierSearchPutsFirstWhatTheCallerUsedMostThenGoesByName` |
| AC-40.4: an expense through an account its payment method does not pay from is refused, `accountNotOffered`, and taken once the account is ticked | `entries.recording` | `settings_test.TestR5_AnExpenseGoesOnlyThroughAnAccountItsMethodPaysFrom` |
| AC-08.1, AC-08.2, AC-08.3, BR-14: the amounts before VAT and after a discount, and the VAT of an entry. **Retired 7 Nov 2026:** no VAT, discount or amount before VAT is stored or shown, only the total; the VAT statement works each total's VAT out at the configured rate (the owner, redix-api #96 D4, UC-047) | - | - |
| BR-24: a payment that differs from its bill, its own date and bank fees. **Retired 7 Nov 2026:** an expense is paid its total on its own date (the owner, redix-api #96 D7, D10) | - | - |

No QR code is read: the invoice QR was removed from the app, the web and the API (the owner, 23 Nov 2026, findings row 303).

## On the web: Add entry (redix-api #166)

The web's Add entry is the app's screen in a tab of its own, opened by Entries' Add entry button (gray, with its reason, without RecordEntries or in a finished project, as the app's is). It offers what the app's routes answer: the tables from `entries.Offered`, each named as the app's picker names it; the table's columns, its item's set's, from `entries.AskedColumns`, in their order; the payment methods from `settings.MethodsOf` and the accounts from `accounts.ListOf`, only those the method pays from; a purchase's suppliers from `suppliers.Search`. Changing the table, the method or the supplier search draws the form again with what was typed. Saving records through `entries.Record`, the rule the app's route and a project file's load run, as a draft or sent for approval. For whoever may attach files, the form takes the entry's file where its set has a column holding one, named as that column is, a picture or a PDF, kept before the entry through `attachments.Keep`, the rule `POST /projects/{id}/attachments` runs, and named by the entry; a refused form carries the file it kept, so it is not chosen again, and the file field stands outside the form, joined to it, so changing the table keeps it chosen (#175 D3). Its pages are in `go-backend/web` (`addentry.go`, `addentry.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/addEntry?table=&method=&supplierText=&…` | Add entry, drawn with what was typed | `200` the tab's content |
| `GET /entry-figures?table=&amount=&outside=&entry=` | A contract payment's figures as the form stands, drawn again as the amount or inside and outside change | `200` the figures |
| `POST /entry` | Records the form, `submit=draft` or `submit=send` | `200` the form again: emptied and saying it was kept, the new entry in the details panel; or as typed, saying why not and marking the column refused |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Add entry offers the caller's tables, methods and accounts, records through the app's rule, and shows the new entry (UC-022, FR-41) | `entries.Record`, `web.site.recordEntry` | `TestWeb_R166_UC022_AddEntryRecordsThroughTheAppsRuleAndShowsTheEntry` |
| What cannot be saved says why and keeps what was typed: an amount that is no number, a refusal of the API's (BR-12); a finished project records nothing (AC-04.1) | `web.entryForm.whatIsWrong`, `entries.Record` | `TestWeb_R166_UC022_AddEntrySaysWhyNotAndKeepsWhatWasTyped` |
| A failing database answers 500 and keeps nothing | `changes.Writer.Run` | `TestWeb_R166_AddEntryAnswersAFailingDatabaseWith500` |
| A contract payment shows the contract's value, what is paid and what remains after it; past the value it warns and still saves, saying the contract is overrun; outside the contract it takes nothing from what remains (BR-04, FR-13) | `contracts.StandingOf`, the one owner a payment's answer asks too | `TestWeb_R166_BR04_AContractPaymentShowsTheContractsFiguresAsTheAmountChanges` |
| Add entry takes the entry's file for whoever may attach files, kept before the entry and carried by a refused form; one that is no picture or PDF is refused in the app's words (#175 D3) | `web.keepEntryFile`, `attachments.Keep`, `entries.Record` | `TestWeb_R175_D3_AddEntryKeepsTheFileItTakesAsTheAppsInvoiceSection` |
| The file is named as its column is, and not asked where the set has no column holding one (redix-api #193 R8) | `web.site.addEntryTab` | `TestWeb_R193_AddEntryAsksTheFileAsItsColumnIsNamedAndNoneWhereTheSetHasNone` |
