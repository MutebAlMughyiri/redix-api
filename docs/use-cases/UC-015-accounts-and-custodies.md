[Documentation](../README.md) › UC-015

# UC-015: Manage accounts and cash custodies

**What it is for:** defining where a project's money sits: its bank accounts and cash custodies, each holding what its approved entries and transfers moved and, for a custody, who holds it (FR-22).
**Who uses it:** whoever holds the Accounts group's permissions in the project, each change its own (redix-api #208 R3). Everyone with access reads them (BR-31, AC-22.1).
**Issue:** redix-api #33; the app side is redix-app #34.

## How it fits together

An account belongs to one project (BR-33). Its type is set when it is added and never changes. A cash custody must have a custodian, who must be in the project; a bank account may have one, as when a field supervisor carries the card.

`account_custodians` says who holds what, one row per account at most, and no row means nobody. It answers BRS open question 4: Field spends only from accounts they hold. `accounts.ListOf`, asked for the offered ones, is that rule, and `GET .../accounts/offered` serves it. Finance holds `ChargeAnyAccount`, so it is offered every active account.

`balance` is what the account's approved entries and transfers moved, by their sign (`AccountMoney`). An account has no opening balance since redix-app #89 (10 Nov 2026), the owner's formula: revenue less expenses equals the total of actual balances.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/accounts` | `ReadProject` | `200` every account, banks first and then in the order added, disabled ones too |
| `GET /projects/{projectId}/accounts/offered` | `ReadProject` | `200` what the caller may spend from |
| `POST /projects/{projectId}/accounts` with `{ type, name, custodianId }` | `AddAccounts` | `200`; `400` `invalidName`, `custodianRequired` or `unknownCustodian` |
| `PUT /projects/{projectId}/accounts/{id}` with `{ name, custodianId }` | `EditAccounts` | The same; `404` |
| `POST /projects/{projectId}/accounts/{id}/disable` | `DisableAccounts` | `200`; `404` |
| `POST /projects/{projectId}/accounts/{id}/enable` | `DisableAccounts` | `200`; `404` |
| `DELETE /projects/{projectId}/accounts/{id}` | `DeleteAccounts` | `200` deletes an account nothing names, its history staying; `404`; `409` `accountInUse` when an entry, an actual-balances check or a transfer names it (BR-15) |
| `GET /projects/{projectId}/accounts/history?account=&by=&before=&text=` | `ReadProject` | `200` a page of the accounts' history (redix-app #89): accounts added, changed, disabled, enabled or deleted, a custodian changed, transfers, entries once approved (one removed by redix-api #119 leaves it), actual-balances checks; newest first, `pageSize` a page (UC-070), the next after `before`; `account` keeps one account's lines, `by` one person's (UC-069 D6), `text` the lines whose accounts, people, the name it had or the amount hold it, Arabic spelling read alike (redix-app #104); an entry's money only for whoever sees its table (BR-31); `400` `unknownAccount` for one not in the project |
| `GET /projects/{projectId}/members` | `ReadProject` | `200` the project's people active there (redix-api #126) by name, once each, as `{ id, displayName }`, for choosing a custodian |

`custodianId` is left out when nobody holds the account. Every change also answers `409` `projectFinished` in a finished project. An account answers as `{ id, type, name, balance, custodianId, custodianName, isMine, isActive, isUsed }`, where `custodianId` and `custodianName` are empty when nobody holds it, and `isMine` says the caller does.

## Tables

| Table | Holds |
| --- | --- |
| `Accounts` | Each project's accounts |
| `account_custodians` | Who holds which account |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 357: the accounts an entry may name have one owner, the picker's and recording's: an active one the person holds, any active one with `ChargeAnyAccount`, any active one for revenue; `GET /accounts/offered` lists an expense's, the web's Add entry a revenue's too | `accounts.Offered`, `accounts.ListOf`, `entries.refusalOfAccount` | `web. |
| An edit is `PUT` on the account's own route, and a `POST` to it answers `405` and changes nothing (redix-api #98) | the router | `ManageAccountsAndCashCustodiesTest.anEditIsPutAndAPostToItIsRefused` |
| A delete is `DELETE` on the account's own route; the old `POST …/delete` is gone (redix-api #98) | the router | `ManageAccountsAndCashCustodiesTest.aDeleteIsDeleteAndTheOldDeleteRouteIsGone` |
| A bank account is added, holding nothing until an entry or a transfer moves money into it | `accounts.Routes.add` | `ManageAccountsAndCashCustodiesTest.financeAddsABankAccountWithItsOpeningBalance`, `ManageAccountsAndCashCustodiesTest.financeAddsACashCustodyHeldBySomeoneInTheProject`, `ManageAccountsAndCashCustodiesTest.aBankAccountMayHaveACustodian`, `ManageAccountsAndCashCustodiesTest.banksComeFirstThenInTheOrderTheyWereAdded` |
| A cash custody is held by someone in the project | `accounts.Routes.add`, `accounts.handTo` | `ManageAccountsAndCashCustodiesTest.financeAddsABankAccountWithItsOpeningBalance`, `ManageAccountsAndCashCustodiesTest.financeAddsACashCustodyHeldBySomeoneInTheProject`, `ManageAccountsAndCashCustodiesTest.aBankAccountMayHaveACustodian`, `ManageAccountsAndCashCustodiesTest.banksComeFirstThenInTheOrderTheyWereAdded` |
| A bank account may have a custodian | `accounts.Routes.refused` | `ManageAccountsAndCashCustodiesTest.financeAddsABankAccountWithItsOpeningBalance`, `ManageAccountsAndCashCustodiesTest.financeAddsACashCustodyHeldBySomeoneInTheProject`, `ManageAccountsAndCashCustodiesTest.aBankAccountMayHaveACustodian`, `ManageAccountsAndCashCustodiesTest.banksComeFirstThenInTheOrderTheyWereAdded` |
| An overdrawn account may open below zero. **Retired with the opening balance (redix-app #89, 10 Nov 2026):** money enters an account only through entries and transfers | - | - |
| A cash custody needs a custodian, on adding and on editing | `accounts.Routes.refused` | `ManageAccountsAndCashCustodiesTest.anAccountNeedsANameOfAtMost100Characters`, `ManageAccountsAndCashCustodiesTest.aCashCustodyNeedsACustodian`, `ManageAccountsAndCashCustodiesTest.anEditCannotLeaveACashCustodyWithNobody`, `ManageAccountsAndCashCustodiesTest.aCustodianMustBeInTheProject` |
| A custodian must be in the project (BR-33) | `accounts.Routes.refused`, `users.Routes.member` | `ManageAccountsAndCashCustodiesTest.anAccountNeedsANameOfAtMost100Characters`, `ManageAccountsAndCashCustodiesTest.aCashCustodyNeedsACustodian`, `ManageAccountsAndCashCustodiesTest.anEditCannotLeaveACashCustodyWithNobody`, `ManageAccountsAndCashCustodiesTest.aCustodianMustBeInTheProject` |
| An account needs a name of 1 to 100 characters | `accounts.Routes.refused` | `ManageAccountsAndCashCustodiesTest.anAccountNeedsANameOfAtMost100Characters`, `ManageAccountsAndCashCustodiesTest.aCashCustodyNeedsACustodian`, `ManageAccountsAndCashCustodiesTest.anEditCannotLeaveACashCustodyWithNobody`, `ManageAccountsAndCashCustodiesTest.aCustodianMustBeInTheProject` |
| An opening balance has two decimals (NFR-04) and a limit. **Retired with the opening balance (redix-app #89, 10 Nov 2026):** money enters an account only through entries and transfers | - | - |
| An edit changes the name and the custodian; the type never changes | `accounts.Routes.edit`, `accounts.handTo` | `ManageAccountsAndCashCustodiesTest.anEditChangesTheNameAndTheCustodianAndIsInTheHistory` |
| A changed opening balance is in the History table, old and new. **Retired with the opening balance (redix-app #89, 10 Nov 2026):** money enters an account only through entries and transfers | - | - |
| An account an entry names still changes its name | `accounts.Routes.edit` | `ManageAccountsAndCashCustodiesTest.anEditChangesTheNameAndTheCustodianAndIsInTheHistory` |
| A disabled account leaves entry and stays on the list (BR-15) | `accounts.ListOf` | `ManageAccountsAndCashCustodiesTest.financeIsOfferedEveryActiveAccount`, `ManageAccountsAndCashCustodiesTest.fieldIsOfferedOnlyTheAccountsTheyHold`, `ManageAccountsAndCashCustodiesTest.fieldHoldingNothingIsOfferedNothing`, `ManageAccountsAndCashCustodiesTest.fieldIsNotOfferedADisabledAccountTheyHold`, `ManageAccountsAndCashCustodiesTest.enablingBringsAnAccountBackIntoEntry` |
| Banks come first, then in the order added | `accounts.ListOf` | `ManageAccountsAndCashCustodiesTest.financeAddsABankAccountWithItsOpeningBalance`, `ManageAccountsAndCashCustodiesTest.financeAddsACashCustodyHeldBySomeoneInTheProject`, `ManageAccountsAndCashCustodiesTest.aBankAccountMayHaveACustodian`, `ManageAccountsAndCashCustodiesTest.banksComeFirstThenInTheOrderTheyWereAdded` |
| A custodian sees their custody and every other account, and changes none (AC-22.1, BR-31) | `accounts.ListOf`, `accounts.Map` | `ManageAccountsAndCashCustodiesTest.everyoneWithAccessReadsAccountsAndOnlyFinanceChangesThem`, `ManageAccountsAndCashCustodiesTest.aCustodianSeesTheirCustodyAndEveryOtherAccountWithoutChangingThem`, `ManageAccountsAndCashCustodiesTest.oneProjectsAccountsAreNeverAnothers`, `ManageAccountsAndCashCustodiesTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| Field is offered only what they hold, and only while it is active (open question 4) | `accounts.ListOf` | `ManageAccountsAndCashCustodiesTest.financeIsOfferedEveryActiveAccount`, `ManageAccountsAndCashCustodiesTest.fieldIsOfferedOnlyTheAccountsTheyHold`, `ManageAccountsAndCashCustodiesTest.fieldHoldingNothingIsOfferedNothing`, `ManageAccountsAndCashCustodiesTest.fieldIsNotOfferedADisabledAccountTheyHold`, `ManageAccountsAndCashCustodiesTest.enablingBringsAnAccountBackIntoEntry` |
| Finance is offered every active account | `access.ChargeAnyAccount` | `ManageAccountsAndCashCustodiesTest.financeIsOfferedEveryActiveAccount`, `ManageAccountsAndCashCustodiesTest.fieldIsOfferedOnlyTheAccountsTheyHold`, `ManageAccountsAndCashCustodiesTest.fieldHoldingNothingIsOfferedNothing`, `ManageAccountsAndCashCustodiesTest.fieldIsNotOfferedADisabledAccountTheyHold`, `ManageAccountsAndCashCustodiesTest.enablingBringsAnAccountBackIntoEntry` |
| One project's accounts are never another's (BR-33) | `access.Gate.Needs`, `accounts.Routes.account` | `ManageAccountsAndCashCustodiesTest.everyoneWithAccessReadsAccountsAndOnlyFinanceChangesThem`, `ManageAccountsAndCashCustodiesTest.aCustodianSeesTheirCustodyAndEveryOtherAccountWithoutChangingThem`, `ManageAccountsAndCashCustodiesTest.oneProjectsAccountsAreNeverAnothers`, `ManageAccountsAndCashCustodiesTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes` | `ManageAccountsAndCashCustodiesTest.everyoneWithAccessReadsAccountsAndOnlyFinanceChangesThem`, `ManageAccountsAndCashCustodiesTest.aCustodianSeesTheirCustodyAndEveryOtherAccountWithoutChangingThem`, `ManageAccountsAndCashCustodiesTest.oneProjectsAccountsAreNeverAnothers`, `ManageAccountsAndCashCustodiesTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| Everyone with access reads; each change needs its own permission | `accounts.Map` | `ManageAccountsAndCashCustodiesTest.everyoneWithAccessReadsAccountsAndOnlyFinanceChangesThem`, `ManageAccountsAndCashCustodiesTest.aCustodianSeesTheirCustodyAndEveryOtherAccountWithoutChangingThem`, `ManageAccountsAndCashCustodiesTest.oneProjectsAccountsAreNeverAnothers`, `ManageAccountsAndCashCustodiesTest.aFinishedProjectRefusesEveryChangeAndStaysReadable` |
| The people to choose among are the active ones, once each, with nothing but a name | `users.Routes.members` | `ManageAccountsAndCashCustodiesTest.theMembersListNamesEachActivePersonOnceWithNothingElse`, `ManageAccountsAndCashCustodiesTest.everyoneWithAccessReadsTheMembersAndNobodyElse` |
| AC-22.2, BR-39: an account is added with no opening balance and holds nothing until money moves into it; an approved entry or a transfer moves it, a draft, a waiting or a rejected entry never, and it may go below zero | `accounts.Add`, `accounts.Balances` | `ManageAccountsAndCashCustodiesTest.financeAddsABankAccountWithItsOpeningBalance`, `ManageAccountsAndCashCustodiesTest.financeAddsACashCustodyHeldBySomeoneInTheProject`, `ManageAccountsAndCashCustodiesTest.aBankAccountMayHaveACustodian`, `ManageAccountsAndCashCustodiesTest.banksComeFirstThenInTheOrderTheyWereAdded`, `TransferBetweenAccountsTest.aBalanceMovesOnlyWithApprovedEntriesAndMayGoBelowZero` |
| AC-22.3, BR-15: an account an entry, a check or a transfer names is not deleted, `accountInUse`, and may still be disabled; one nothing names is deleted, its history kept in its project | `accounts.Delete` | `TransferBetweenAccountsTest.anAccountIsDeletedOnlyWhenNothingNamesIt` |
| AC-22.4, BR-40: nothing refuses an entry for its account's balance; when what waits on an account passes what it holds, the inbox says by how much, the shared line says the account falls short, and a transfer of the gap clears both | `entries.accountShortByOf` | `TransferBetweenAccountsTest.aBalanceMovesOnlyWithApprovedEntriesAndMayGoBelowZero`, `TransferBetweenAccountsTest.theInboxSaysByHowMuchWhatWaitsIsShortOfItsAccount`, `TransferBetweenAccountsTest.theEntriesListCarriesTheShortfallADraftCountsItselfAndApprovalForgetsIt` |
| AC-23.2, BR-41: a transfer to the same account, of no amount, touching a disabled account or another project's, or of more than the account holds is refused and nothing moves; one that passes counts at once in both balances and never in the surplus | `accounts.Transfer` | `TransferBetweenAccountsTest.aTransferIsRefusedWhereItMayNotMoveAndNothingMoves`, `TransferBetweenAccountsTest.aTransferMovesMoneyBetweenTwoAccountsAtOnceAndNeverTheSurplus` |

## On the web: Accounts (redix-api #168)

The web's Accounts is the app's screen in the shell. Its card is the last count of the actual balances from `accounts.LatestOf`, the function `GET /projects/{id}/reconciliations/latest` calls too: the surplus the books make, the actual total and their difference, explained while there is one, or that nothing was counted yet. Under it the accounts from `accounts.ListOf`, banks then cash custodies, each with its type, custodian, the last count and its balance. A row opens the account in the details panel, where whoever holds disableAccounts disables or enables it (`accounts.Activate`) and whoever holds deleteAccounts deletes it, asked first (`accounts.Delete`); Delete stands gray with its reason while the account is in use. New account, in the head, and Edit, in the panel, ask in the panel what the app's account dialog asks: the name, the type for a new one, and who holds it among the project's members. They keep it through `accounts.Add` and `accounts.Edit`, the rules `POST /projects/{id}/accounts` and `PUT …/accounts/{accountId}` call too. Transfer, in the head for whoever holds transferMoney once two accounts are active, asks in the panel from which account - its balance now under it - to which, the amount, the date and notes, and moves it through `accounts.Transfer`, the rule `POST /projects/{id}/transfers` calls too (FR-23); the list beside it shows the balances after. Update («تحديث»), for whoever holds reconcileAccounts and sees every table (`access.Whole`), opens the count in a tab of its own: each account's actual balance, filled from the last count, its books' balance under it, and the total and the difference worked out again as a balance changes; it keeps them through `accounts.Enter`, the rule `POST /projects/{id}/reconciliations` calls too (FR-24), then closes and brings Accounts to the front with the new figures. History («السجل») opens the account history in a tab, from `entries.AccountHistoryOf`, the function `GET /projects/{id}/accounts/history` calls too: each line as the app's says it, an approved entry's saying who approved it, searched and narrowed by account and person, with Show more. Its pages are in `go-backend/web` (`accounts.go`, `accounts.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/accounts` | Accounts, with the last count's card | `200` the tab's content |
| `GET /details/account/{id}` | An account in the details panel; `?asking=delete` asks before Delete | `200` the panel; `404` for an account not in the list |
| `GET /details/account/new`, `GET /details/account/{id}?asking=edit` | New account's or Edit's form in the details panel | `200` the form; `404` without `AddAccounts`, or `EditAccounts` for Edit |
| `POST /account`, `POST /account/{id}/edit` | Keeps the form: `name`, `type` for a new one, `custodian` | `200` the panel showing the account, Accounts beside it holding it; or the form again saying why not; `403` without `AddAccounts`, or `EditAccounts` for Edit |
| `GET /details/transfer?from=` | Transfer's form in the details panel, drawn again as the account it moves from changes | `200` the form; `404` without `TransferMoney` or two active accounts |
| `POST /transfer` | Moves the amount: `from`, `to`, `amount`, `date`, `notes` | `200` the panel closed, Accounts beside it with the balances after; or the form again saying why not, a finished project among them (AC-04.1); `403` without `TransferMoney` |
| `GET /tab/reconcile` | The count, in its tab | `200` the tab's content; for whoever may not update it, what it needs |
| `GET /count-figures?balance.<account>=` | The count's total and difference as typed | `200` the figures; `404` for whoever may not update it |
| `POST /count` | Keeps the balances typed, `balance.<account>` each | `200` Accounts in front with the new figures, the count's tab closed; or the count again saying why not; `403` for whoever may not update it |
| `GET /tab/accountHistory?text=&account=&by=` | The account history, in its tab | `200` the tab's content; an account no longer in the project lists nothing |
| `GET /account-history?before=&text=&account=&by=` | The next page of the account history, after the line `before` | `200` its lines, with Show more again while there is more |
| `POST /account/{id}/disable`, `/enable`, `/delete` | An account's action, through the rule the app's route runs, behind its gate | `200` the panel saying what it did or why not, the row beside it; a deleted account leaves the list; `403` without the action's own permission, `DisableAccounts` or `DeleteAccounts`; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Accounts lists the accounts by type, with the last count's card (UC-015) | `accounts.ListOf`, `accounts.LatestOf` | `redixweb.AccountsTest.accountsListsTheBankAccountWithItsBalanceAndSaysNothingWasCountedYet` |
| Disable and Enable as the app's; an account in use is only disabled, its Delete gray with the reason and refused; an unused one is deleted, asked first (BR-15) | `accounts.Activate`, `accounts.Delete` | `redixweb.AccountsTest.anAccountInUseIsDisabledAndEnabledAgainAndCannotBeDeleted` |
| New account and Edit as the app's dialog: a cash custody needs its custodian, a name 1 to 100 letters; the list then holds it (UC-015) | `accounts.Add`, `accounts.Edit` | `redixweb.AccountsTest.newAccountAddsACashCustodyHeldByTheManagerUnderTheCustodies`, `redixweb.AccountsTest.aCustodysHolderIsChosenAmongTheProjectsPeopleOnly` |
| A custodian not in the project is refused; a finished project keeps nothing (AC-04.1); a failing database answers 500 | `accounts.refusalOf`, `web.site.keepAccount` | `redixweb.AccountsTest.anAccountsNameIsRequiredAndHoldsTheApisLongestName` |
| Transfer moves money between two active accounts as the app's, refusing more than the first holds; it needs `TransferMoney`; a failing database answers 500 (FR-23) | `accounts.Transfer` | `redixweb.AccountsTest.transferOpensOnceTwoAccountsAreActiveAndRefusesMoreThanTheAccountHolds`, `redixweb.AccountsTest.aTransferMovesMoneyBetweenTheProjectsActiveAccountsOnly` |
| A transfer saved once the project is finished leaves the form open saying so, and moves nothing (AC-04.1) | `web.site.transfer` | `redixweb.AccountsTest.aTransferSavedAfterTheProjectWasFinishedSaysTheProjectIsFinished` |
| The count keeps the actual balance of each account typed, its total and difference following what is typed; an account left empty is left out and shows unchecked, a figure that is no number is refused `invalidAmount`, and a count with none typed `nothingCounted` (the owner, 24 Nov 2026, redix-api #107 D1); Accounts then shows them (FR-24) | `accounts.Enter`, `web.count` | `redixweb.AccountsTest.updatingTheActualBalancesKeepsTheCountAndAccountsShowsItsTotal`, `ReconcileAccountBalancesTest.aCountMayLeaveAccountsOutButNotEveryOneAndNoneOfAnotherProject` |
| The count needs `ReconcileAccounts` and sight of every table, its Update gray with the reason otherwise (redix-api #208 R1); a failing database answers 500 | `web.page.countRefusal` | `redixweb.AccountsTest.updateTheActualBalancesIsGrayWithItsReasonOnceATableIsUntickedForThePerson` |
| The account history says each line as the app's does, narrowed by account and searched by amount and names; a failing database answers 500 (redix-app #89) | `entries.AccountHistoryOf`, `web.accountLineValues` | `redixweb.AccountsTest.theAccountHistoryTellsAnApprovedEntryAndWhoApprovedIt` |
| Each of an account's actions needs its own permission, a finished project changes nothing (AC-04.1), a failing database answers 500 | `web.site.accountAction` | - |

## Left to later use cases

| What | Use case |
| --- | --- |
| An entry refusing an account its creator may not spend from, through `entries.refusalOfAccount` | The purchase and contractor payment entry use cases |
| A balance that moves with approved entries, in `Account.Balance` | The same |
| Reconciliation, which the canvas draws on the same screen; custody top-ups were removed on 8 Nov 2026, and transfers came back on 10 Nov (redix-app #89 R3) | UC-040 |
| A partner's pocket, a third type of account | Retired by redix-api #99: someone paying with their own money puts it in «رأس المال» first (redix-api #96, D27), so no account holds it |
