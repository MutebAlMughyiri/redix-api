[Documentation](../README.md) › UC-017

# UC-017: Manage suppliers

**What it is for:** keeping one clean supplier register in each project, so a purchase can only name a supplier from the list (BR-19) and one VAT number is one supplier (BR-16).
**Who uses it:** whoever holds `AddSupplier`, `EditSuppliers`, `DisableSuppliers` or `ApproveSuppliers` in the project changes it, each its own change (redix-api #208 R3). Whoever holds `SeeSuppliers` reads it; Add entry's search finds a supplier for whoever records (redix-api #208).
**Issue:** redix-api #35; the app side is redix-app #36.

## How it fits together

A supplier belongs to one project (BR-33), so the same company in two projects is two rows, each with the same VAT number. `Suppliers.VatNumber` is optional, and empty means nothing more than that none was given (the owner, 7 Nov 2026: "if no vat number added when adding new supplier that is means nothing"); a filtered unique index holds a number to one supplier in a project, and lets any number of suppliers have none.

A VAT number is optional and, when given, any number of at most 20 digits (BR-16; the owner, 7 Nov 2026: "just a number has max 20 digit numbers and not required and can keep it empty with remove toogle not vat registered"). Two suppliers of a project still cannot share one.

A supplier has no usual item: Add entry asks the table first and the supplier inside it, so nothing read one (findings row 446, the owner, 5 Dec 2026). Migration 00048 dropped `supplier_default_items` and its words; its History lines stay.

The register starts with the general cash supplier (`Supplier.GeneralCashSupplier`, مورد نقدي عام), for expenses with no supplier: `projects.ApproveProject` adds it when the admin approves the project, in the admin's name. It is an ordinary row.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/suppliers?take=&before=&text=` | `SeeSuppliers` | `200` by name, disabled ones included, as `{ id, name, vatNumber, mobile, status, isActive }`. The empty string stands for no number or mobile; `status` is `approved` or `pendingApproval`. `text` keeps those whose name, VAT number or mobile holds it, as `spelling.Holds` reads it (FR-43), through `suppliers.Searched`, the rule the web's Suppliers calls too (redix-api #235 D7). A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `POST /projects/{projectId}/suppliers` with `{ name, vatNumber, mobile }` | `AddSupplier` (UC-019) | `201` with the supplier; `400` `invalidName`, `invalidVatNumber` or `invalidMobile`. Two suppliers may share a VAT number since 24 Nov 2026 (the owner, redix-api #107 D1: `vatNumberTaken` dropped) |
| `PUT /projects/{projectId}/suppliers/{id}` with the same | `EditSuppliers` | `200`; the same refusals, leaving a supplier its own number; `404` |
| `POST /projects/{projectId}/suppliers/{id}/disable`, `.../enable` | `DisableSuppliers` | `200`; `404`; disabling the general cash supplier `409` `generalCashSupplier` |

Anything but `name` may be left out. Every change also answers `409` `projectFinished` in a finished project.

## Tables

| Table | Holds |
| --- | --- |
| `Suppliers` | Each project's register, with who added each supplier |

## Rules and where they live

The tests are in redix-api-automation, `redixapi.ManageSuppliersTest` most of them.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Finance adds a supplier with its name, VAT number and mobile (FR-06) | `suppliers.Add` | `redixweb.SuppliersTest.suppliersListsTheGeneralCashSupplierAndNewSupplierAddsOneWithItsVatNumber`, `redixweb.SuppliersTest.aSupplierDisabledFromItsPanelStaysInSuppliersSaidDisabledAndEnableBringsItBack`, `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| A number another supplier holds is refused, naming that supplier (AC-06.1). **Retired 24 Nov 2026:** two suppliers may share a VAT number (the owner, redix-api #107 D1) | - | `redixweb.SuppliersTest.suppliersListsTheGeneralCashSupplierAndNewSupplierAddsOneWithItsVatNumber`, `redixweb.SuppliersTest.aSupplierDisabledFromItsPanelStaysInSuppliersSaidDisabledAndEnableBringsItBack` adds two of one number |
| BR-16: a VAT number is none, or any number of at most 20 digits; anything else is refused (the owner, 7 Nov 2026) | `suppliers.refusalOf` | `ManageSuppliersTest.aVatNumberIsNoneOrAnyNumberOfAtMost20Digits`, `ManageSuppliersTest.aVatNumberOfMoreThan20DigitsOrAnythingButDigitsIsRefused`, `ManageSuppliersTest.twoSuppliersMayShareAVatNumber`, `ManageSuppliersTest.aSupplierNeedsANameOfAtMost100Characters`, `ManageSuppliersTest.aMobileMayHaveAtMost20Characters`, `ManageSuppliersTest.aSuppliersMobileIsDigitsOnAddAndOnEdit`, `QuickaddASupplierPendingApprovalTest.whatFieldAddsIsValidatedAsAnySupplier`, `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| Any number of suppliers may have no number | `suppliers.refusalOf`, which compares no number with another | `ManageSuppliersTest.aVatNumberIsNoneOrAnyNumberOfAtMost20Digits`, `ManageSuppliersTest.aVatNumberOfMoreThan20DigitsOrAnythingButDigitsIsRefused`, `ManageSuppliersTest.twoSuppliersMayShareAVatNumber`, `ManageSuppliersTest.aSupplierNeedsANameOfAtMost100Characters`, `ManageSuppliersTest.aMobileMayHaveAtMost20Characters`, `ManageSuppliersTest.aSuppliersMobileIsDigitsOnAddAndOnEdit`, `QuickaddASupplierPendingApprovalTest.whatFieldAddsIsValidatedAsAnySupplier` |
| An edit changes a supplier and leaves it its own number | `suppliers.Routes.edit` | `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| An edit can take the number and the mobile away | `suppliers.typedInto` | `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| A name has 1 to 100 characters, a mobile at most 20, in ASCII digits with a leading `+` at most | `suppliers.refusalOf`, `users.IsAcceptableMobile` | `ManageSuppliersTest.aVatNumberIsNoneOrAnyNumberOfAtMost20Digits`, `ManageSuppliersTest.aVatNumberOfMoreThan20DigitsOrAnythingButDigitsIsRefused`, `ManageSuppliersTest.twoSuppliersMayShareAVatNumber`, `ManageSuppliersTest.aSupplierNeedsANameOfAtMost100Characters`, `ManageSuppliersTest.aMobileMayHaveAtMost20Characters`, `ManageSuppliersTest.aSuppliersMobileIsDigitsOnAddAndOnEdit`, `QuickaddASupplierPendingApprovalTest.whatFieldAddsIsValidatedAsAnySupplier` |
| Disabled, it stays in the register, never deleted (BR-15) | No delete route; `suppliers.Routes.activate` | `ManageSuppliersTest.aDisabledSupplierStaysInTheRegisterAndCanBeEnabled`, `SearchSuppliersTest.aDisabledSupplierIsNotOffered` |
| The register lists suppliers by name | `suppliers.Routes.list` | `ManageSuppliersTest.financeAddsASupplierWithAllItsDetails`, `ManageSuppliersTest.anEditChangesASupplierAndLeavesItItsOwnNumber`, `ManageSuppliersTest.anEditCanTakeTheVatNumberAndTheMobileAway`, `ManageSuppliersTest.theRegisterListsSuppliersByName` |
| An approved project starts with the general cash supplier | `projects.ApproveProject`, `suppliers.AddGeneralCash` | `ManageSuppliersTest.anApprovedProjectStartsWithTheGeneralCashSupplier`, `ManageSuppliersTest.theGeneralCashSupplierCannotBeDisabled`, `ManageSuppliersTest.theGeneralCashSupplierCanBeRenamedAndStaysTheGeneralOne`, `ManageSuppliersTest.aSupplierNamedLikeTheGeneralOneCanBeDisabled` |
| The general cash supplier can be renamed and never disabled, by a flag set at approval, so another supplier with its name can | `suppliers.AddGeneralCash`, `suppliers.Routes.activate` | `ManageSuppliersTest.anApprovedProjectStartsWithTheGeneralCashSupplier`, `ManageSuppliersTest.theGeneralCashSupplierCannotBeDisabled`, `ManageSuppliersTest.theGeneralCashSupplierCanBeRenamedAndStaysTheGeneralOne`, `ManageSuppliersTest.aSupplierNamedLikeTheGeneralOneCanBeDisabled` |
| Everyone with access reads the register (BR-31) | `access.ReadProject` | `QuickaddASupplierPendingApprovalTest.whatFieldAddsWaitsForApproval`, `QuickaddASupplierPendingApprovalTest.aPendingSupplierIsOfferedToWhoAddedItAndToFinanceOnly`, `QuickaddASupplierPendingApprovalTest.everyoneWithAccessSeesAPendingSupplierInTheRegister` |
| Each change of a supplier needs its own permission | `suppliers.Map` | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |
| One project's suppliers are never another's (BR-33) | `access.Gate.Needs`, the `SupplierOf` query, by id and project | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes` | `ManageSuppliersTest.everyoneWithAccessReadsTheRegister`, `ManageSuppliersTest.onlyFinanceChangesSuppliers`, `ManageSuppliersTest.oneProjectsSuppliersAreNeverAnothers`, `ManageSuppliersTest.aFinishedProjectRefusesEveryChangeAndStaysReadable`, `QuickaddASupplierPendingApprovalTest.onlyFinanceAndFieldAddSuppliers`, `QuickaddASupplierPendingApprovalTest.aFinishedProjectRefusesWhatFieldAdds`, `SearchSuppliersTest.everyoneWithAccessSearches`, `SearchSuppliersTest.aSearchNeverReachesAnotherProject` |

## On the web: Suppliers (redix-api #170)

The web's Suppliers is the app's screen in the shell, its item in the side menu before Contracts: every supplier of the register, disabled ones included, by name, from `suppliers.ListOf`, the function `GET /projects/{id}/suppliers` calls too, everyone who reads the project seeing it. Each row says what the app's row says: its name, quiet once disabled, then that it is disabled or waits for approval, and its VAT number. The search finds a name, a VAT number or a mobile, as the app's does. A row opens the supplier in the details panel with its VAT number and mobile. Whoever holds addSupplier, in a project not finished, adds a supplier from the head - New supplier stands gray with its reason for anyone else - and edits, disables or enables one in the panel, as the app's dialog and row menu do: the name, the VAT number and the mobile; kept through `suppliers.Add`, `suppliers.Edit` and `suppliers.Activate`, the rules `POST`, `PUT …/{supplierId}` and `…/disable|enable` call too. Its pages are in `go-backend/web` (`suppliers.go`, `suppliers.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/suppliers?text=` | Suppliers, searched | `200` the tab's content |
| `GET /details/supplier/{id}` | A supplier in the details panel; `?asking=edit` Edit's form | `200` the panel; `404` for a supplier the register does not hold |
| `GET /details/supplier/new` | New supplier's form in the details panel | `200` the form; `404` without `AddSupplier` |
| `POST /supplier`, `POST /supplier/{id}/edit`, `POST /supplier/{id}/disable`, `POST /supplier/{id}/enable` | Keeps the form (`name`, `vatNumber`, `mobile`), or disables or enables the supplier | `200` the panel showing the supplier, Suppliers beside it; or the form or the panel saying why not; `403` without the action's own permission; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Suppliers lists the register, disabled suppliers included, each row as the app's says it; the search finds a name, VAT number or mobile | `suppliers.ListOf`, `suppliers.Searched`, `web/suppliers.supplierDetails` | `redixweb.SuppliersTest.suppliersListsTheGeneralCashSupplierAndNewSupplierAddsOneWithItsVatNumber` |
| Scrolling to the end adds the page after the last supplier shown, with the search typed, with no Show more button (redix-api #235 R5); a supplier opened in the panel leaves the pages shown as they were | `web/suppliers.site.suppliersNext`, `web/shell.NextPageMark` | `redixweb.SuppliersTest.scrollingToTheEndOfSuppliersAddsTheSuppliersAfterTheLastOneShownAndTheMarkGoesOnceNoneIsLeft`, `redixweb.SuppliersTest.theNextPageOfSuppliersKeepsTheSearchTyped`, `redixweb.SuppliersTest.aSupplierOpenedFromAListWithMoreToShowLeavesTheFirstPageAndItsNextOneAsTheyWere` |
| New supplier, Edit, Disable and Enable as the app's: a name 1 to 100 letters, a VAT number of at most 20 digits another supplier does not hold (BR-16), a mobile; the general cash supplier is never disabled (BR-15) | `suppliers.Add`, `suppliers.Edit`, `suppliers.Activate`, `structure.OfferedOf` | `redixweb.SuppliersTest.suppliersListsTheGeneralCashSupplierAndNewSupplierAddsOneWithItsVatNumber`, `redixweb.SuppliersTest.aSupplierDisabledFromItsPanelStaysInSuppliersSaidDisabledAndEnableBringsItBack` |
| Each of a supplier's changes needs its own permission; a finished project changes nothing (AC-04.1); a failing database answers 500 | `web/suppliers.site.keepSupplier` | `redixweb.SuppliersTest.aSupplierTheProjectDoesNotHoldAnUnknownActionNewSupplierWithoutItsPermissionAndAnActionWithoutItsPermissionAreRefusedByTheirAddresses` |

## Left to later use cases

| What | Use case |
| --- | --- |
| A purchase saved only with a supplier from the register (BR-19) | UC-022 "Record a purchase expense" |
| A supplier with no number having no VAT in the VAT statement's workbook (AC-06.2) | Retired 7 Nov 2026: an empty number means nothing, so the workbook works the VAT out of every total |
