[Documentation](../README.md) › UC-013

# UC-013: Manage columns

**What it is for:** deciding what an entry asks and what a report prints, without a code change (FR-41). A project keeps named column sets and named lists of its own, and every item points at the set it asks with (redix-api #193).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads them.
**Issue:** redix-api #31 and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the app side is redix-app #32.

## How it fits together

**A column set** is named and holds columns. An item points at one for its tables, and at one for its contracts when its type takes contracts; `Both` points at two. A change to a set reaches every item using it (R11). An item that needs columns of its own takes a copy of its set under its own name, and then changes alone (AC-41.3).

**A column** has a name, what it holds, whether it is required, whether it prints, and its place in the set. What it holds never changes (BR-21).

| What it holds | Kept | In a set |
| --- | --- | --- |
| Text, a number, an amount of money, a date, a choice of a list | Under the column's key, in the entry's `ColumnValues` | Any number of them |
| The entry's date, the entry's amount | In the entry's own place | One of each, always. Renamed and moved, never removed (R7, BR-20) |
| The description, the supplier, the account, the payment method, the part of the contract, the file | In the entry's own place | One of each, or none (R8) |

A column's key is drawn at random when the column is made, and no code names one (R15, R20). What an entry asks is read from the columns of its item's set alone.

**A list** is named and belongs to the project (R9). Each choice has an id, a name and a sign, `none`, `plus` or `minus`. An entry keeps the id of the choice it chose, so a choice keeps its entries whatever it is called. A sign decides the direction of the amount of the entry that chooses it, so a set holds at most one column whose list has signs (redix-api #129). A choice is stopped and offered again, never deleted (D4), so no entry points at nothing.

A new project starts with one list and one set, for its رأس المال alone ([UC-012](UC-012-categories-and-items.md), R12). Everything else is added by hand, or imported from another project's file ([UC-071](UC-071-load-a-project-file.md)).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/column-sets` | `ReadProject` | `200` each set in order: `{ id, name, columns, items, forTables, forContracts }`, how many columns it has and items use it, and the types a new item of which is offered it first (G11) |
| `POST /projects/{projectId}/column-sets` with `{ name }` | `ManageStructure` | `201` its id; the set has its date and its amount; `400` `invalidName`; `409` `setNameTaken` |
| `PUT /projects/{projectId}/column-sets/{setId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `setNameTaken` |
| `DELETE /projects/{projectId}/column-sets/{setId}` | `ManageStructure` | `200`; `404`; `409` `setInUse` while an item uses it |
| `GET /projects/{projectId}/column-sets/{setId}/columns` | `ReadProject` | `200` `{ id, key, name, holds, isRequired, showInReports, listId, choices: [{ id, name, sign, isOffered }] }`, in order; `404` |
| `POST /projects/{projectId}/column-sets/{setId}/columns` with `{ name, holds, listId, isRequired, showInReports }` | `ManageStructure` | `200`; `400` `invalidName`, `invalidHolds` or `signedListExists`; `404`; `409` `columnNameTaken` or `holdsTaken` |
| `POST /projects/{projectId}/column-sets/{setId}/columns/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/column-sets/{setId}/columns/{columnId}` with `{ name, isRequired, showInReports }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `columnNameTaken` or `fixedColumn` |
| `GET /projects/{projectId}/column-sets/{setId}/columns/{columnId}/use` | `ManageStructure` | `200` `{ items, entries }`: how many items ask it and how many entries hold it; `404` |
| `DELETE /projects/{projectId}/column-sets/{setId}/columns/{columnId}` | `ManageStructure` | `200`; `404`; `409` `fixedColumn` |
| `GET /projects/{projectId}/lists` | `ReadProject` | `200` each list in order, with its choices |
| `POST`, `PUT …/{listId}`, `DELETE …/{listId}` of `/projects/{projectId}/lists` with `{ name }` | `ManageStructure` | `201` its id, `200`; `400` `invalidName`; `404`; `409` `listNameTaken`, or `listInUse` while a column offers it |
| `POST /projects/{projectId}/lists/{listId}/choices` with `{ name, sign }` | `ManageStructure` | `200`; `400` `invalidName` or `signedListExists` with the set's name under `set`; `404`; `409` `choiceNameTaken` |
| `PUT /projects/{projectId}/lists/{listId}/choices/{choiceId}` with `{ name, sign, isOffered }` | `ManageStructure` | As adding one |
| `POST /projects/{projectId}/lists/{listId}/choices/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/items/{itemId}/column-sets` with `{ setId, contractsSetId }` | `ManageStructure` | `200`; `404` for an item, or a set its type needs, that the project does not hold |
| `POST /projects/{projectId}/items/{itemId}/own-columns` with `{ ofContracts }` | `ManageStructure` | `200`; `404` for an item, or one that points at no such set |

Every change also answers `409` `projectFinished` in a finished project. `holds` is `text`, `number`, `money`, `date`, `list`, `entryDate`, `entryAmount`, `description`, `supplier`, `account`, `paymentMethod`, `agreement` or `file`.

## Tables

| Table | Holds |
| --- | --- |
| `column_sets` | A project's column sets: name, place |
| `set_columns` | A set's columns: key, name, what it holds, required, printed, place |
| `column_lists` | The list a column offers, a row for each column that holds one |
| `lists`, `list_choices` | A project's lists, and each one's choices: name, sign, whether offered, place |
| `item_column_sets` | The set an item asks its tables with, and the one it asks its contracts with, a row for each it has |

## Rules and where they live

The tests are Go's, in `internal/structure/columns_test.go`, `internal/structure/accepts_test.go`, `internal/structure/configurable_test.go`, `internal/entries/columns_test.go`, `internal/entries/credit_note_test.go` and `internal/entries/expenses_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R7, R11: a new set holds the date and the amount; it is renamed, and deleted while no item uses it | `structure.CreateSet`, `structure.DeleteSet` | `TestR193_R7_R11_ANewSetHoldsTheDateAndTheAmountAndIsRenamedAndDeletedWhileNoItemUsesIt` |
| AC-41.1, R11: a change to a set reaches every item using it, and no other | `structure.CreateColumn`, `structure.ColumnsOf` | `TestR193_R11_AChangeToASetReachesEveryItemUsingItAndNoOther`, `TestFR41_AC41_1_BR21_R193_ARequiredColumnIsAskedOfTheItemsOfItsSetWhenSendingUntilItIsRemoved` |
| AC-41.3: an item given its own columns takes a copy of its set under its own name, and no other item changes | `structure.GiveOwnColumns` | `TestAC41_3_R193_R11_AnItemGivenItsOwnColumnsChangesAlone` |
| BR-20, R7, R8: every column is removed but the date and the amount, which are renamed and moved and change nothing else | `structure.RemoveColumn`, `structure.EditColumn` | `TestR193_R7_R8_BR20_EveryColumnIsRemovedButTheDateAndTheAmount` |
| AC-41.2, BR-21: removing a column takes the values kept under it off the entries of every item using the set, each with its History line, which keeps the value as it was | `entries.DeleteColumn` | `TestR193_R7_D2_RemovingAColumnTakesItsValuesOffTheEntriesOfEveryItemUsingItsSet` |
| D2: what an entry keeps in its own place stays on it when its column is removed | `entries.DeleteColumn` | `TestR193_D2_WhatAnEntryKeepsInItsOwnPlaceStaysOnItWhenItsColumnIsRemoved` |
| AC-41.2: before a column is removed, it says how many items ask it and how many entries hold it | `entries.UseOf` | `TestR193_R7_AColumnSaysHowManyItemsAskItAndHowManyEntriesHoldIt` |
| R8: the account is optional like any other column; an entry of a set without one moves no account | `entries.askedIn` | `TestR193_R8_TheAccountIsOptionalLikeAnyOtherColumn` |
| R8, R10: a set has one column of each fact of the entry, and any number of values | `structure.CreateColumn` | `TestR193_R8_R10_ASetTakesOneColumnOfEachFactOfTheEntryAndAnyNumberOfValues` |
| A column is refused for its name, for one the set has, or for what it holds | `structure.CreateColumn`, `structure.EditColumn` | `TestUC013_R193_AColumnIsRefusedForItsNameOrWhatItHolds` |
| What a column holds never changes (BR-21) | `structure.EditColumn`; no request carries it | `TestR193_R7_R8_BR20_EveryColumnIsRemovedButTheDateAndTheAmount` |
| BR-20, AC-41.2: an order names every column of the set exactly once, the date and the amount too | `structure.ReorderColumns` | `TestBR20_AC41_2_AnOrderNamesEveryColumnOfTheSetExactlyOnce` |
| R9, D4: a list and its choices are the project's; a choice is renamed, signed, stopped and offered again, never deleted; a list a column offers is not deleted | `structure.CreateList`, `structure.EditChoice`, `structure.DeleteList` | `TestR193_R9_AProjectsListAndItsChoicesAreTheProjects` |
| redix-api #129: a set holds at most one list whose choices give a sign, whether the column or the sign comes second | `structure.refuseTwoSigned`, `structure.refuseASecondSigned` | `TestR129_R193_R9_ASetTakesOneListWhoseChoicesGiveASign` |
| R4, R9: a list of the project's own decides the direction of an amount, as «نوع القيد» does | `structure.ChosenIn` | `TestR193_R9_R4_AListOfTheProjectsOwnDecidesTheDirectionOfAnAmount`, `TestR193_R9_NawAlQaydIsAColumnOfAListOfShiraPlusAndMurtajaMinus` |
| redix-api #129, R5: a value fits its column or is refused naming it; an entry keeps the id of the choice chosen, and a choice's name is refused | `structure.Column.Accepts` | `TestRow346_R193_R15_AColumnAcceptsWhatItHolds`, `TestFR41_R129_R5_AValueFitsItsColumnOrIsRefusedNamingIt` |
| R15, R20: nothing of a template is written in the code: no column's key, and no table, column or list by its name, but what a new project starts with | The whole code | `TestR193_R15_R20_NothingOfATemplateIsWrittenInTheCode` |
| BR-26, R4: an issued report keeps its own copy of its columns, whatever becomes of them after | `reports.Issue` | `TestBR26_R193_R4_AKeptReportIsAnsweredAsItWasIssuedWithItsOwnCopyOfItsColumns` |
| BR-33: everyone with access reads, only whoever holds `ManageStructure` changes, one project's route never reaches another's, and a finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, `structure.setIn`, `structure.listIn` | `TestBR33_AC04_1_WhoReadsAndChangesSetsAndListsOfTheirProjectAloneWhileItIsNotFinished` |
| Every change is a line of the History | `structure.change` | `TestUC069_EveryChangeToTheStructureIsInTheHistory` |
| AC-41.1 to AC-41.3 as «نموذج» and «كل البنود» asked them, FR-38's default columns of a type: **retired** (redix-api #193 R11), read the rows above | | |

## On the web: Column sets, Columns and Lists (redix-api #174, #193)

Column sets and Lists are the app's two screens as tabs of the side menu, for whoever shapes the structure: a new one, gray in a finished project, then each set with how many columns it has and items use it, or each list with its choices. A row opens in the details panel with Open, Rename and Delete. Open shows its columns or its choices in their own tab, moved by dragging or with Alt+Up and Alt+Down. New column asks its name, what it holds - values, the project's lists, or facts of the entry, those the set has already gray -, required and in reports. Removing a column asks first, saying what goes and what stays. A choice asks its name and its sign, and is stopped and offered again. The pages are in `go-backend/web` (`shape.go`, `columns.go`, `choices.go` and their templates).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/columnSets`, `GET /tab/lists` | A project's sets, or its lists | `200` the tab's content; out of the menu without ManageStructure |
| `GET /details/named/{kind}/{id}` | A set or a list in the details panel; `?asking=rename` or `delete`; `id` `new` for a new one | `200` the panel or its form; `404` without ManageStructure, or for one the project does not hold |
| `POST /named/{kind}/new/add`, `…/{id}/rename`, `…/{id}/delete` | Keeps a new set or list, its name, or deletes it | `200` it in the panel with its tab beside it, or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `GET /tab/setColumns?set={id}`, `GET /tab/listChoices?list={id}` | A set's columns, or a list's choices | `200` the tab's content; its title only for one the project does not hold |
| `GET /details/column-set/{set}/{id}`, `GET /details/list/{list}/{id}` | A column or a choice in the details panel, or its form; a column's `?asking=edit` or `delete` | As above |
| `POST /column-set/{set}/new/add`, `…/{id}/edit`, `…/{id}/delete`, `POST /column-set/{set}/reorder` | Keeps a column, deletes it, or keeps their order | As above |
| `POST /list/{list}/new/add`, `…/{id}/edit`, `…/{id}/stop`, `…/{id}/offer`, `POST /list/{list}/reorder` | Keeps a choice, stops it, offers it again, or keeps their order | As above |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Column sets and lists are made, renamed and deleted as the app's, refused over a name taken or while in use (R9, R11) | `structure.CreateSet`, `CreateList` and their like | `TestWeb_R193_R11_R9_ColumnSetsAndListsAreMadeRenamedAndDeleted` |
| A set's columns list as the app's screen, the date and the amount marked fixed | `structure.ColumnsIn`, `web.setShown` | `TestWeb_R174_UC013_ColumnsListAsTheAppsScreen` |
| New column, Edit and Delete as the app's dialogs: Delete asked first, naming what goes and what stays; the order kept, refused when it is not exactly the set's columns (AC-41.1, AC-41.2, BR-20, BR-21) | `structure.CreateColumn`, `EditColumn`, `entries.DeleteColumn`, `structure.ReorderColumns` | `TestWeb_R174_UC013_NewEditAndDeleteAColumnAsTheAppsDialogs` |
| A list's choices are added, changed, stopped and offered again as the app's (R9, D4) | `structure.CreateChoice`, `EditChoice`, `ReorderChoices` | `TestWeb_R193_R9_AListsChoicesAreAddedChangedStoppedAndOffered` |
| An item chooses its sets, or takes its own columns (R11, AC-41.3) | `structure.ChooseSets`, `GiveOwnColumns` | `TestWeb_R193_R11_AnItemChoosesItsColumnSetsOrTakesItsOwn` |
| Columns are for whoever shapes the structure; a finished project shows them without handles and changes nothing (AC-04.1); a failing database answers 500 | `web.site.keepColumn`, `web.site.reorderColumns` | `TestWeb_R174_UC013_ColumnsAreForWhoeverShapesTheStructure` |
