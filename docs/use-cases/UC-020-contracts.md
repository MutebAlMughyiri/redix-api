[Documentation](../README.md) › UC-020

# UC-020: Manage contracts

**What it is for:** recording what each contractor was promised, to follow what was paid and what remains (BR-04).
**Who uses it:** whoever holds `ManageSettings` in the project, which is Finance, changes them. Everyone with access reads them.
**Issue:** redix-api #38; the app side is redix-app #39.

## How it fits together

A contractor is a supplier of the project (the database design's decision 2), so a contractor payment's tax invoice has the contractor's VAT number. A contract is a table ticked «عقد» of an expense item (redix-api #193 R24): its row of `contracts` has its table's id, and its item, its place and its columns are its table's. It is added here, or as a table of its item ([UC-012](UC-012-categories-and-items.md)), through the one rule.

The remaining lives on the contract: `Contract.RemainingAfter(paid)` and `IsOverrunBy(paid)`. What was paid comes from the ledger through `ContractMoney`, since UC-027 "Record a contractor payment".

An amendment is an edit of the terms: the value, open value, unit price, quantity and notes. The contractor and item change too while no payment names the contract, whatever became of that payment; once one does they stay, because a payment's VAT follows the contractor and its row holds the table.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/contracts` | `ReadProject` | `200` in the order added, disabled ones included, as `{ id, supplierName, itemName, setId, value, isOpenValue, unitPrice, quantity, notes, paid, remaining, remainingAfterApproval, isOverrun, standingWordKey, isActive }` |
| `POST /projects/{projectId}/contracts` with `{ supplierId, itemId, setId, value, isOpenValue, unitPrice, quantity, notes }` | `ManageSettings` | `200`, `setId` its columns; `404` for a set the project does not hold; `400` `setNeeded` (redix-api #193 R44), `unknownSupplier`, `itemNotOffered`, `invalidValue`, `invalidUnitPrice`, `invalidQuantity` or `invalidNotes` |
| `PUT /projects/{projectId}/contracts/{id}` with `{ setId, value, isOpenValue, unitPrice, quantity, notes }`, and `{ supplierId, itemId }` for any that is to change | `ManageSettings` | `200`; `400` for the terms and the parties, as above; `404`; `409` `contractHasPayments`, changing nothing |
| `POST /projects/{projectId}/contracts/{id}/disable`, `.../enable` | `ManageSettings` | `200`; `404` |

`unitPrice`, `quantity` and `notes` may be left out. Every change also answers `409` `projectFinished` in a finished project.

## Tables

| Table | Holds |
| --- | --- |
| `Contracts` | Each project's contracts, with their contractor, item and terms |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Finance adds a contract with its contractor, item and value (FR-07) | `contracts.Routes.add` | `ManageContractsTest.financeAddsAContractWithItsContractorItemAndValue`, `ManageContractsTest.aNewContractHasItsWholeValueRemaining` |
| A new contract has its whole value remaining | `ContractMoney` | `ManageContractsTest.financeAddsAContractWithItsContractorItemAndValue`, `ManageContractsTest.aNewContractHasItsWholeValueRemaining` |
| The remaining is the value less what was paid inside (AC-07.1, BR-04) | `contracts.Remaining` | `TheRemainingIsTheValueLessWhatWasPaidInsideTheContract` |
| A payment beyond the value leaves a negative remaining, with an alert (AC-07.1) | `contracts.Overrun` | `APaymentBeyondTheValueLeavesANegativeRemainingWithAnAlert` |
| An open-value contract adds up, with no remaining and no alert (AC-07.2) | `contracts.Remaining`, `IsOverrunBy` | `AnOpenValueContractAddsUpWithNoRemainingAndNoAlert` |
| An open-value contract keeps no value | `contracts.Terms.into` | `ManageContractsTest.anOpenValueContractKeepsNoValue` |
| A value is above zero, with at most two decimals (NFR-04) | `contracts.Terms.refusal`, `Money` | `ManageContractsTest.aValueIsAboveZeroWithAtMostTwoDecimals`, `ManageContractsTest.aUnitPriceAndAQuantityAreNotBelowZeroWithAtMostTwoDecimals`, `ManageContractsTest.notesHaveAtMost1000Characters` |
| A unit price and a quantity are not below zero, with at most two decimals | `contracts.Terms.refusal`, `Money` | `ManageContractsTest.aValueIsAboveZeroWithAtMostTwoDecimals`, `ManageContractsTest.aUnitPriceAndAQuantityAreNotBelowZeroWithAtMostTwoDecimals`, `ManageContractsTest.notesHaveAtMost1000Characters` |
| Notes have at most 1000 characters | `contracts.Terms.refusal` | `ManageContractsTest.aValueIsAboveZeroWithAtMostTwoDecimals`, `ManageContractsTest.aUnitPriceAndAQuantityAreNotBelowZeroWithAtMostTwoDecimals`, `ManageContractsTest.notesHaveAtMost1000Characters` |
| The contractor is an active supplier of the project (BR-15, BR-33) | `contracts.refusalOfParties` | `ManageContractsTest.theContractorIsAnActiveSupplierOfTheProject`, `ManageContractsTest.anItemOfExpensesTakesContractsAndOneOfRevenueTakesNone`, `ManageContractsTest.aDisabledItemTakesNoNewContract` |
| The item is an active one of expenses (redix-api #193 R24, G25), and its columns the project's | `structure.Offers` | `ManageContractsTest.theContractorIsAnActiveSupplierOfTheProject`, `ManageContractsTest.anItemOfExpensesTakesContractsAndOneOfRevenueTakesNone`, `ManageContractsTest.aDisabledItemTakesNoNewContract` |
| An amendment changes the terms and keeps the contractor | `contracts.Routes.amend` | `ManageContractsTest.anAmendmentChangesTheTermsAndKeepsTheContractor`, `ManageContractsTest.anAmendmentCanMakeAContractOpenValue`, `ManageContractsTest.anAmendmentAnswersAsAddingDoes` |
| A contract answers what will remain once its waiting payments are approved, and the word of how it stands - disabled, overrun, open value, not started, running - which the app and the web show and no longer work out (findings row 297) | `contracts.List`, `standingWordKeyOf`, `StandingOf` | `ManageContractsTest.aContractAnswersTheWordOfHowItStands`, `ManageContractsTest.aContractAnswersWhatRemainsOnceItsWaitingPaymentsAreApproved` |
| A contract answers its parties, and whether any payment names it | `ContractView`, `contracts.Routes.list` | `ManageContractsTest.financeAddsAContractWithItsContractorItemAndValue`, `ManageContractsTest.aNewContractHasItsWholeValueRemaining` |
| A contract's contractor and item change while it has no payments, in the History table, old and new; new ones answer as adding does | `contracts.Routes.amend`, `amendContractRequest` | `ManageContractsTest.aContractsPartiesChangeWhileItHasNoPaymentsAndTheHistoryShowsThemOldAndNew`, `ManageContractsTest.aContractWithAnyPaymentKeepsItsPartiesAndChangesNothing`, `ManageContractsTest.newPartiesAnswerAsAddingDoes` |
| Any payment, even a draft or a rejected one, holds them, and a refusal changes nothing; the terms can still change | `contracts.Routes.amend` | `ManageContractsTest.aContractsPartiesChangeWhileItHasNoPaymentsAndTheHistoryShowsThemOldAndNew`, `ManageContractsTest.aContractWithAnyPaymentKeepsItsPartiesAndChangesNothing`, `ManageContractsTest.newPartiesAnswerAsAddingDoes` |
| Every change of a contract is in the History table | `contracts.keep` | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Disabled, it stays on the list, never deleted | No delete route | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Contracts show in the order added | `contracts.Routes.list` | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Everyone with access reads them; only Finance changes them (BR-31) | `access.ReadProject`, `ManageSettings` | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| One project's contracts are never another's (BR-33) | `access.Gate.Needs`, the `ContractOf` query, by id and project | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| A project's exported tables carry no contract (redix-api #193 R13) | `projectfile.Export` | `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes` | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| FR-31: the contracts show each contract's value, what is paid and what is left, and an overrun, on the Contracts list the app and the web show; a contract's own report has its PDF and workbook, and the all-contracts files went (findings row 285, the owner, 1 Dec 2026) | `contracts.List`, `contracts.Remaining`, `contracts.Overrun` | `contracts.ManageContractsTest.theRemainingIsTheValueLessWhatWasPaidInsideTheContract, ManageContractsTest.aPaymentBeyondTheValueLeavesANegativeRemainingWithAnAlert |

## On the web: Contracts (redix-api #170)

The web's Contracts is the app's screen in the shell: every contract, disabled ones included, in the order added, from `contracts.List`, the function `GET /projects/{id}/contracts` calls too, everyone who reads the project seeing them. Each row holds the contractor, the item, the value - open for an open-value contract -, what was paid and what remains - nothing for an open-value contract, in brackets once overrun -, and where it stands, as the app's chip says it: disabled, overrun, open value, not started or running. The filters - all, overrun, open value - each say how many they keep, and the search finds a contractor, an item, the notes or the value, as the app's does. A row opens the contract in the details panel with its terms, its notes, its documents, each handed over from the panel (#175 D3), and what waits for approval with what will remain once it is approved. Whoever manages the project's settings, in a project not finished, adds a contract from the head - New contract stands gray with its reason for anyone else - and amends, disables or enables one in the panel, as the app's dialog and card menu do: the contractor among the suppliers the search finds (`suppliers.Search`), the item among those taking contractor payments (`structure.OfferedOf`), open value, the value, unit price, quantity and notes; a contract a payment names only says its contractor and item. A figure that is no number is refused before sending, as the app's dialog refuses it; the rest are `contracts.Add`, `contracts.Amend` and `contracts.Activate`, the rules `POST`, `PUT …/{contractId}` and `…/disable|enable` call too. The contract's report and its PDF and Excel stand gray until Reports (redix-api #171) opens them. Its pages are in `go-backend/web` (`contracts.go`, `contracts.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/contracts?filter=&text=` | Contracts, filtered and searched | `200` the tab's content |
| `GET /details/contract/{id}` | A contract in the details panel; `?asking=edit` Edit's form, drawn again as its contractor search changes | `200` the panel; `404` for a contract the project does not hold |
| `GET /details/contract/new` | New contract's form in the details panel, drawn again as its contractor search changes | `200` the form; `404` without ManageSettings |
| `POST /contract`, `POST /contract/{id}/edit`, `POST /contract/{id}/disable`, `POST /contract/{id}/enable` | Keeps the form (`contractor`, `item`, `openValue`, `value`, `unitPrice`, `quantity`, `notes`; an empty contractor or item keeps the contract's own), or disables or enables the contract | `200` the panel showing the contract, Contracts beside it; or the form or the panel saying why not; `403` without ManageSettings; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Contracts lists each contract's value, paid and remaining, an overrun in brackets, open value as open; the filters count and keep as the app's; the search finds contractor, item, notes or value; the panel says what waits and what will remain (BR-04) | `contracts.List`, `web.contractStanding`, `web.contractWaiting`, `web.searchHolds` | `redixweb.ContractsTest.contractsListsAContractWithItsValuePaidAndRemainingAndItsPanelSaysItHasNotStarted` |
| New contract, Edit, Disable and Enable as the app's: a value above zero unless open, figures that are numbers with at most two decimals, an active supplier as contractor; contractor and item fixed once a payment names the contract | `web.contractTyped.terms`, `contracts.Add`, `contracts.Amend`, `contracts.Activate` | `redixweb.ContractsTest.aContractDisabledFromItsPanelStaysInContractsSaidDisabledAndEnableBringsItBack`, `redixweb.ContractsTest.aContractsContractorIsChosenAmongTheActiveSuppliersOnly` |
| A contract's changes need ManageSettings; a finished project changes nothing (AC-04.1); a failing database answers 500 | `web.site.keepContract` | - |
| New contract and Edit take the contract's documents for whoever may attach files, each kept before the contract through `attachments.Keep`, a refused form carrying those it kept; the panel hands each over (#175 D3) | `web.keepContractDocuments`, `contracts.Add`, `contracts.Amend` | - |

## Left to later use cases

| What | Use case |
| --- | --- |
| The contract's document, through `ContractAttachments` | UC-021 "Store an invoice or receipt attachment" |
| The contracts report | UC-051 "Contracts report" |

A contract is for an item of the project, not a unit, since 7 November 2026 (redix-api #96): the unit, the shared unit and their tests went with it.
