[Documentation](../README.md) › UC-019

# UC-019: Quick-add a supplier pending approval

**What it is for:** adding a missing supplier without leaving the expense being entered, while what the field adds still waits for Finance (FR-44, BR-30).
**Who uses it:** whoever holds `AddSupplier` in the project, which is Finance and Field.
**Issue:** redix-api #37; the app side is redix-app #38.

## How it fits together

There is one route that adds a supplier, UC-017's, because the rules are the same (BR-16, BR-19) and only the status differs: whoever holds `ApproveSuppliers` adds an approved supplier, and anyone else one pending approval (redix-api #208 R3).

A pending supplier is in the register for everyone to see, marked. It is offered to pick (`suppliers.Routes.search`) only to who added it and to whoever holds `ApproveSuppliers`.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /projects/{projectId}/suppliers` with `{ name, vatNumber }` | `AddSupplier` | `201` with the supplier and its `status`; the refusals of UC-017; `409` `projectFinished` |
| `GET /projects/{projectId}/suppliers/search?text=...` | `ReadProject` | UC-018's, with what is on offer to the caller |

## Tables

No new table: it uses `suppliers.status` and `suppliers.created_by_user_id`. Whoever may add one holds `AddSupplier`, ticked per person per project in `project_permissions`.

## Rules and where they live

The tests are in redix-api-automation, `redixapi.ManageSuppliersTest` and `redixapi.QuickaddASupplierPendingApprovalTest` most of them.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| What Field adds waits for approval, and shows so (AC-44.1) | `suppliers.Add` | `QuickaddASupplierPendingApprovalTest.whatFieldAddsWaitsForApproval`, `QuickaddASupplierPendingApprovalTest.aPendingSupplierIsOfferedToWhoAddedItAndToFinanceOnly`, `QuickaddASupplierPendingApprovalTest.everyoneWithAccessSeesAPendingSupplierInTheRegister` |
| What Finance adds is approved at once | `suppliers.Add` | `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| What Field adds is validated as any supplier (BR-16) | `suppliers.refusalOf` | `ManageSuppliersTest.aVatNumberIsNoneOrAnyNumberOfAtMost20Digits`, `ManageSuppliersTest.aVatNumberOfMoreThan20DigitsOrAnythingButDigitsIsRefused`, `ManageSuppliersTest.twoSuppliersMayShareAVatNumber`, `ManageSuppliersTest.aSupplierNeedsANameOfAtMost100Characters`, `ManageSuppliersTest.aMobileMayHaveAtMost20Characters`, `ManageSuppliersTest.aSuppliersMobileIsDigitsOnAddAndOnEdit`, `QuickaddASupplierPendingApprovalTest.whatFieldAddsIsValidatedAsAnySupplier` |
| A pending supplier already holds its number. **Retired 24 Nov 2026:** two suppliers may share a VAT number (the owner, redix-api #107 D1) | - | - |
| A pending supplier is offered to who added it and to Finance only (step 3) | `suppliers.Routes.search` | `QuickaddASupplierPendingApprovalTest.whatFieldAddsWaitsForApproval`, `QuickaddASupplierPendingApprovalTest.aPendingSupplierIsOfferedToWhoAddedItAndToFinanceOnly`, `QuickaddASupplierPendingApprovalTest.everyoneWithAccessSeesAPendingSupplierInTheRegister` |
| Everyone with access sees it in the register, marked (BR-31) | `suppliers.Routes.list` | `QuickaddASupplierPendingApprovalTest.whatFieldAddsWaitsForApproval`, `QuickaddASupplierPendingApprovalTest.aPendingSupplierIsOfferedToWhoAddedItAndToFinanceOnly`, `QuickaddASupplierPendingApprovalTest.everyoneWithAccessSeesAPendingSupplierInTheRegister` |
| Only Finance and Field add suppliers | `access.AddSupplier` | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |
| Field changes nothing else | `access.EditSuppliers`, `access.DisableSuppliers` | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |
| A finished project refuses it (AC-04.1) | `access.Gate.Changes` | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |
| The web's Add entry offers Quick add as the app's picker does: it starts from what the search held, digits the VAT number; it adds the supplier and picks it, keeping what was typed, a VAT number another supplier holds as well (redix-api #107 D1, Use the existing one gone with its check); whoever does not hold approveSuppliers is told it waits for approval | `web/entries.site.quickAddSupplier`, `suppliers.Add` | `redixweb.AddEntryTest.quickAddAddsAMissingSupplierFromAddEntryAndPicksItAVatNumberAnotherHoldsAsWell` |
| The web's Quick add reads a VAT number typed in Arabic digits as Western ones, as the suppliers page does | `web/entries.site.quickAddSupplier`, `spelling.WesternDigits` | `redixweb.AddEntryTest.quickAddReadsAVatNumberTypedInArabicDigits` |
| The web's Quick add stands gray for whoever may not add suppliers, saying it needs «إضافة مورد», and in a finished project, saying so (redix-api #208 R1, R7) | `web/shell.Page.Refusal` | `redixweb.ChangeEntryTest.quickAddStandsGrayForWhoeverMayNotAddSuppliersSayingSo` |

## Left to later use cases

| What | Use case |
| --- | --- |
| Approving the first expense on a supplier approves it; rejecting it leaves it pending (AC-44.1, BR-30) | UC-032 "Approve or reject entries" |
| An entry refusing a supplier not on offer to its creator | UC-022 "Record a purchase expense" |
