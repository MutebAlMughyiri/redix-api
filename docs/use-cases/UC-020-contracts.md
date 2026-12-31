[Documentation](../README.md) › UC-020

# UC-020: Manage contracts

**What it is for:** recording what each contract of the project promises, to follow what was paid and what remains (BR-04).
**Who uses it:** whoever holds `AddContracts`, `EditContracts`, `DisableContracts` or `AttachContractDocuments` in the project changes them, each its own change (redix-api #208 R3). Whoever holds `SeeContracts` reads them; whoever records reads the standing contracts of the tables they see, for Add entry (findings row 637).
**Issue:** redix-api #38; the app side is redix-app #39. redix-api #197 "A contract table asks no contractor and no open-value tick: an empty value is a contract with no value yet" took the contractor and the open-value tick away.

## How it fits together

A contract is a table ticked «عقد» of an expense item (redix-api #193 R24): its row of `contracts` has its table's id, and its name, its item, its place and its columns are its table's. It asks no contractor, and a payment into it carries no supplier (redix-api #197 R1, R3, D1). It is added here, or as a table of its item ([UC-012](UC-012-categories-and-items.md)), through the one rule. Its name is its table's, refused as any table's is: the item's own when left empty, and never one another table of the item has (#193 G14, #197 R4).

A value left empty is 0, a contract with no value set yet: `contracts.HasNoValue` answers it, and such a contract has no remaining and no alert (#197 R2, R5).

The remaining is one rule, `contracts.Remaining` and `contracts.Overrun`, of what was paid, which comes from the ledger (`contracts.List`), since UC-027 "Record a contractor payment".

An amendment is an edit of the terms: the name, the value, unit price, quantity and notes, sent whole. The item changes too, payments or not: the contract is its table, and a table moves to another item with its entries, so its payments go with it (redix-api #200 D1).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/contracts` | `SeeContracts` | `200` the contracts the caller sees, a contract in a table they were unticked from left out with its documents (findings row 650), in the order added, disabled ones included, as `{ id, itemId, name, itemName, value, hasNoValue, unitPrice, quantity, notes, paid, remaining, remainingAfterApproval, isOverrun, standingWordKey, isActive, documents }`, `hasNoValue` saying it has no value set. `filter` keeps those `overrun` or with `noValue`, and `text` those whose name, item, notes or value holds it, through `contracts.Kept`, the rule the web's Contracts calls too (redix-api #235 D7). A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `GET /projects/{projectId}/contracts/count` | `SeeContracts` | `200` `{ all, overrun, noValue }`: how many of the contracts the caller sees each filter keeps, which the filter says beside its name, through `contracts.Counted` (redix-api #235 D7) |
| `GET /projects/{projectId}/contracts/standing` | `ReadProject` | `200` the contracts the caller sees, as the list answers each, its `documents` empty: Add entry's figures, as the web's Add entry shows them to a recorder (findings row 637) |
| `POST /projects/{projectId}/contracts` with `{ itemId, name, value, unitPrice, quantity, notes }` | `AddContracts` | `200`, its table named `name` and ticking what the newest contract's ticks, the fixed columns alone before the first (redix-api #196 G10); `400` `itemNotOffered`, `invalidName`, `invalidValue`, `invalidUnitPrice`, `invalidQuantity` or `invalidNotes`; `409` `tableNameTaken` |
| `PUT /projects/{projectId}/contracts/{id}` with `{ name, value, unitPrice, quantity, notes }`, and `{ itemId }` when it is to change | `EditContracts` | `200`; `400` and `409` `tableNameTaken` as above; `400` `itemNotOffered` for an item that is disabled or not of expenses; `404` |
| `POST /projects/{projectId}/contracts/{id}/disable`, `.../enable` | `DisableContracts` | `200`; `404` |

`name`, `value`, `unitPrice`, `quantity` and `notes` may be left out: an empty name is the item's, an empty value none set yet. Every change also answers `409` `projectFinished` in a finished project.

## Tables

| Table | Holds |
| --- | --- |
| `contracts` | Each project's contracts and their terms; their name and item are their table's in `item_tables` |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 637: whoever reads the project reads what each contract they see paid and what remains, without its documents, which `SeeContracts` opens; a contract unticked for them is left out | `contracts.Routes.standing` | `ManageContractsTest.whoeverReadsTheProjectReadsTheFiguresOfTheContractsTheySeeWithoutTheirDocuments` |
| Finance adds a contract with its name, item and value, and no contractor (FR-07, redix-api #197 R1, R4) | `contracts.Add` | `ManageContractsTest.financeAddsAContractWithItsNameItemAndValue` |
| A new contract has its whole value remaining | `contracts.Remaining` | `ManageContractsTest.aNewContractHasItsWholeValueRemaining` |
| The remaining is the value less what was paid inside (AC-07.1, BR-04) | `contracts.Remaining` | `ManageContractsTest.theRemainingIsTheValueLessWhatWasPaidInsideTheContract` |
| A payment beyond the value leaves a negative remaining, with an alert (AC-07.1) | `contracts.Overrun` | `APaymentBeyondTheValueLeavesANegativeRemainingWithAnAlert` |
| A contract with no value adds up, with no remaining and no alert (AC-07.2, redix-api #197 R2) | `contracts.HasNoValue`, `contracts.Remaining`, `contracts.Overrun` | `ManageContractsTest.aContractWithNoValueAddsUpWithNoRemainingAndNoAlert` |
| A value left empty, or 0, is a contract with no value set yet, answered `hasNoValue` (redix-api #197 R2, R5) | `contracts.HasNoValue`, `contracts.List` | `ManageContractsTest.aContractWhoseValueIsLeftEmptyOr0HasNoneSet`, `ManageContractsTest.anAmendmentWithTheValueLeftEmptyLeavesTheContractWithNone` |
| A value typed is not below zero, with at most two decimals (NFR-04, redix-api #197 R6) | `contracts.Terms.refusal`, `Money` | `ManageContractsTest.aValueTypedIsNotBelowZeroWithAtMostTwoDecimals` |
| A unit price and a quantity are not below zero, with at most two decimals | `contracts.Terms.refusal`, `Money` | `ManageContractsTest.aUnitPriceAndAQuantityAreNotBelowZeroWithAtMostTwoDecimals` |
| Notes have at most 1000 characters | `contracts.Terms.refusal` | `ManageContractsTest.notesHaveAtMost1000Characters` |
| A contract is named by its table: the item's own name when left empty, never one another table of the item has, at most 100 characters (redix-api #197 R4, #193 G14) | `structure.Placed`, `structure.tableName` | `ManageContractsTest.aContractIsNamedByItsTableAndNeverAsAnotherTableOfTheItem` |
| The item is an active one of expenses (redix-api #193 R24, G25), and its columns the project's | `contracts.refusalOfItem`, `structure.Offers` | `ManageContractsTest.anItemOfExpensesTakesContractsAndOneOfRevenueTakesNone`, `ManageContractsTest.aDisabledItemTakesNoNewContract` |
| An amendment changes the terms and the name, and answers as adding does | `contracts.Amend` | `ManageContractsTest.anAmendmentChangesTheTermsAndTheName`, `ManageContractsTest.anAmendmentAnswersAsAddingDoes` |
| A contract answers what will remain once its waiting payments are approved, and the word of how it stands - disabled, overrun, no value, not started, running - which the app and the web show and no longer work out (findings row 297) | `contracts.List`, `standingWordKeyOf`, `StandingOf` | `ManageContractsTest.aContractAnswersTheWordOfHowItStands`, `ManageContractsTest.aContractAnswersWhatRemainsOnceItsWaitingPaymentsAreApproved` |
| A contract answers its name and its item | `contracts.View`, `contracts.List` | `ManageContractsTest.aContractAnswersItsNameAndItem` |
| A contract's item changes, the contract going last among the new item's tables; a new item answers as adding does | `contracts.Amend`, `structure.Placed` | `ManageContractsTest.aContractsItemChangesWhileItHasNoPayments`, `ManageContractsTest.aNewItemAnswersAsAddingDoes` |
| redix-api #200 D1: a contract with payments moves to another item with them, what it paid unchanged; its terms change as any contract's | `contracts.Amend`, `structure.EditTable` | `ManageContractsTest.aContractWithPaymentsMovesToAnotherItemWithThem`, `ManageContractsTest.aContractWithAPaymentStillChangesItsTerms`, `redixweb.ContractsTest.aContractWithAPaymentStillOffersItsItemAndMovesToAnotherWithIt` |
| Every change of a contract is in the History table | `contracts.keep` | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Disabled, it stays on the list, never deleted | No delete route | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Contracts show in the order added | `contracts.Routes.list` | `ManageContractsTest.everyChangeOfAContractIsInTheHistory`, `ManageContractsTest.aDisabledContractStaysOnTheListAndCanBeEnabled`, `ManageContractsTest.contractsShowInTheOrderTheyWereAdded` |
| Everyone with access reads them; only Finance changes them (BR-31) | `access.SeeContracts`, each change's own permission | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| One project's contracts are never another's (BR-33) | `access.Gate.Needs`, the `ContractOf` query, by id and project | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| A project's exported tables carry no contract (redix-api #193 R13) | `projectfile.Export` | `LoadAProjectFileTest.aProjectsExportedTablesImportedElsewhereAreTheSameAndAddNothingTheSecondTime` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes` | `ManageContractsTest.everyoneWithAccessReadsContractsAndOnlyFinanceChangesThem`, `ManageContractsTest.oneProjectsContractsAreNeverAnothers`, `ManageContractsTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| FR-31: the contracts show each contract's value, what is paid and what is left, and an overrun, on the Contracts list the app and the web show; a contract's own report has its PDF and workbook, and the all-contracts files went (findings row 285, the owner, 1 Dec 2026) | `contracts.List`, `contracts.Remaining`, `contracts.Overrun` | `ManageContractsTest.theRemainingIsTheValueLessWhatWasPaidInsideTheContract`, `ManageContractsTest.aPaymentBeyondTheValueLeavesANegativeRemainingWithAnAlert` |
| Findings row 701: a contract with no item chosen leaves `itemId` out and is refused `itemNotOffered`, as one of an item it cannot be of | `contracts.addContractRequest`, `contracts.refusalOfItem`, the app's `Contracts.add` | `ManageContractsTest.aContractWithNoItemChosenIsRefusedAsNoItemOffered` |

## On the web: Contracts (redix-api #170)

The web's Contracts is the app's screen in the shell: every contract the person sees, disabled ones included, in the order added, from `contracts.Seen`, the function `GET /projects/{id}/contracts` calls too; a contract in a table they were unticked from is not listed, nor opened in the panel (findings row 650). Each row holds the contract's name, the item, the value - «غير محددة» for a contract with none -, what was paid and what remains - nothing for a contract with no value, in brackets once overrun -, and where it stands, as the app's chip says it: disabled, overrun, no value, not started or running. The filters - all, overrun, no value - each say how many they keep, and the search finds a name, an item, the notes or the value, as the app's does. A row opens the contract in the details panel with its terms, its notes, its documents, each handed over from the panel (#175 D3), and what waits for approval with what will remain once it is approved. Whoever holds addContracts, in a project not finished, adds a contract from the head - New contract stands gray with its reason for anyone else - and amends, disables or enables one in the panel, as the app's dialog and card menu do: the name, the item among those taking contractor payments (`structure.OfferedOf`), the value, left empty while none is set, unit price, quantity and notes; a contract a payment names only says its item (redix-api #197). A figure that is no number is refused before sending, as the app's dialog refuses it; the rest are `contracts.Add`, `contracts.Amend` and `contracts.Activate`, the rules `POST`, `PUT …/{contractId}` and `…/disable|enable` call too. The contract's report and its PDF and Excel stand gray until Reports (redix-api #171) opens them. Its pages are in `go-backend/web` (`contracts.go`, `contracts.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/contracts?filter=&text=` | Contracts, filtered and searched | `200` the tab's content |
| `GET /details/contract/{id}` | A contract in the details panel; `?asking=edit` Edit's form | `200` the panel; `404` for a contract the project does not hold |
| `GET /details/contract/new` | New contract's form in the details panel | `200` the form; `404` without `AddContracts` |
| `POST /contract`, `POST /contract/{id}/edit`, `POST /contract/{id}/disable`, `POST /contract/{id}/enable` | Keeps the form (`name`, `item`, `value`, `unitPrice`, `quantity`, `notes`; an empty item keeps the contract's own), or disables or enables the contract | `200` the panel showing the contract, Contracts beside it; or the form or the panel saying why not; `403` without the action's own permission; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Contracts lists each contract's name, value, paid and remaining, an overrun in brackets, no value as not set; the filters count and keep as the app's; the search finds name, item, notes or value; the panel says what waits and what will remain (BR-04) | `contracts.List`, `contracts.Kept`, `contracts.Counted`, `web/contracts.contractValue`, `web/shell.ContractRemaining`, `web/contracts.contractWaiting` | `redixweb.ContractsTest.contractsListsAContractWithItsValuePaidAndRemainingAndItsPanelSaysItHasNotStarted` |
| Scrolling to the end adds the page after the last contract shown, with no Show more button (redix-api #235 R5) | `web/contracts.site.contractsNext`, `web/shell.NextPageMark` | `redixweb.ContractsTest.scrollingToTheEndOfContractsAddsTheContractsAfterTheLastOneShownAndTheMarkGoesOnceNoneIsLeft` |
| New contract, Edit, Disable and Enable as the app's: the name, refused as a table's; no contractor and no open-value tick; a value left empty is none, figures that are numbers with at most two decimals; the item offered whatever the contract holds (redix-api #197, #200 D1) | `web/contracts.contractTyped.terms`, `contracts.Add`, `contracts.Amend`, `contracts.Activate` | `redixweb.ContractsTest.aContractDisabledFromItsPanelStaysInContractsSaidDisabledAndEnableBringsItBack`, `redixweb.ContractsTest.aContractsFormAsksItsNameAndNoContractorAndANameAnotherTableOfItsItemHasIsRefusedWithItsWords`, `redixweb.ContractsTest.aContractsValueTakesTwoDecimalsAtMostAndLeftEmptyTheContractHasNone` |
| Each of a contract's changes needs its own permission; a finished project changes nothing (AC-04.1); a failing database answers 500 | `web/contracts.site.keepContract` | `redixweb.ContractsTest.aContractTheProjectDoesNotHoldAnActionThereIsNoneOfNewContractWithoutAddingContractsAndAnActionWithoutItsPermissionAreRefusedByTheirAddresses` |
| New contract and Edit take the contract's documents for whoever holds attachContractDocuments, several at once, each kept before the contract through `attachments.Written.Keep`, none when one is refused, a refused form carrying those it kept; the panel hands each over (#175 D3, findings row 657) | `web/contracts.keepContractDocuments`, `web.FormFiles`, `contracts.Add`, `contracts.Amend` | `redixweb.ContractsTest.aContractsDocumentsAreKeptThroughARefusedFormAndItsPanelHandsEachOver`, `redixweb.ContractsTest.aContractsDocumentsStandGrayForWhoeverMayNotAttachThemSayingSo`, `redixweb.ContractsTest.aContractsFormSendingSeveralDocumentsAtOnceKeepsEveryOne`, `redixweb.ContractsTest.aContractsFormWhoseSecondDocumentIsTooLargeLeavesNeitherFileOnDisk` |
| A contract in a table unticked for the person is not on Contracts, app and web, nor opened in the panel; a listed contract's Report opens for whoever holds `SeeContractReports` (the owner, 27 Dec 2026: "Hide it", findings row 650; redix-api #208 D22) | `contracts.Seen` | `ManageContractsTest.contractsLeavesOutAContractInATableUntickedForTheReaderItsDocumentsWithIt`, `ManageContractsTest.contractsListsAContractAgainOnceItsTableIsTickedForTheReader`, `redixweb.ContractsTest.aContractWhoseTableIsUntickedForThePersonLeavesContractsAndItsPanelIsNotFound` |

## Left to later use cases

| What | Use case |
| --- | --- |
| The contract's document, through `ContractAttachments` | UC-021 "Store an invoice or receipt attachment" |
| The contracts report | UC-051 "Contracts report" |

A contract is for an item of the project, not a unit, since 7 November 2026 (redix-api #96): the unit, the shared unit and their tests went with it.
