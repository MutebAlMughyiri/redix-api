[Documentation](../README.md) › UC-013

# UC-013: Manage columns

**What it is for:** deciding what an entry asks and what a report prints, without a code change (FR-41). A project keeps named column sets and named lists of its own, and every table points at the set it asks with (redix-api #193 R23).
**Who uses it:** whoever holds `ManageStructure` in the project, which is Finance. Everyone with access reads them.
**Issue:** redix-api #31 and #193 "Templates and columns: their logic reviewed against what the owner needs, then refactored"; the app side is redix-app #32.

## How it fits together

**A column set** is named and holds columns. Each table of an item points at one, a contract's as any other, so two tables of one sheet may ask different columns (R23). A change to a set reaches every table using it (R11). A table that needs columns of its own takes a copy of its set under its own name, and then changes alone (AC-41.3).

**A column** has a name, what it holds, whether it is required, whether it prints, and its place in the set. What it holds never changes (BR-21).

| What it holds | Kept | In a set |
| --- | --- | --- |
| Text, a number, an amount of money, a date, a choice of a list | Under the column's key, in the entry's `ColumnValues` | Any number of them |
| The entry's date, its movement type, its account, its amount | In the entry's own place; the movement type is the amount's own sign | One of each, always required and always printed. Renamed and moved, never removed (R7, R47, R60, BR-20) |
| The description, the supplier, the payment method, the part of the contract, the file | In the entry's own place | One of each, or none (R8) |

**The movement type**, «نوع الحركة», is «إضافة مبلغ» or «سحب مبلغ», and alone decides whether an entry's amount is added to its table or taken out (R47, R48, R49). It starts empty on a new entry, and the amount is always typed above zero. An entry keeps its amount below zero when it was taken out, so an entry kept before says its movement type too (R50).

**A new column** goes before the amount while the amount is last, so the total keeps the end of the row (R54). A part of the entry is added by one tap under its own name, a value by its name alone, and a list by one tap or made there with its choices (R51, R52, R53).

A column's key is drawn at random when the column is made, and no code names one (R15, R20). What an entry asks is read from the columns of its table's set alone.

**A list** is named and belongs to the project (R9). Each choice has an id and a name, and moves no amount (R49). An entry keeps the id of the choice it chose, so a choice keeps its entries whatever it is called. A list is made with its choices, all of it or nothing (R53). A choice is stopped and offered again, never deleted (D4), so no entry points at nothing.

A new project starts with no set and no list ([UC-012](UC-012-categories-and-items.md), R43): each is added by hand, or imported from another project's file ([UC-071](UC-071-load-a-project-file.md)).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/column-sets` | `ReadProject` | `200` each set in order: `{ id, name, columns, tables, forTables, forContracts }`, how many columns it has and tables use it, and where it is offered first: the sides whose newest table uses it, and whether the newest contract does (D25) |
| `POST /projects/{projectId}/column-sets` with `{ name }` | `ManageStructure` | `201` its id; the set has its date, its movement type, its account and its amount, in that order (R47, R60); `400` `invalidName`; `409` `setNameTaken` |
| `PUT /projects/{projectId}/column-sets/{setId}` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `setNameTaken` |
| `DELETE /projects/{projectId}/column-sets/{setId}` | `ManageStructure` | `200`; `404`; `409` `setInUse` while a table uses it |
| `GET /projects/{projectId}/column-sets/{setId}/columns` | `ReadProject` | `200` `{ id, key, name, holds, isRequired, showInReports, listId, choices: [{ id, name, isOffered }] }`, in order; `404` |
| `POST /projects/{projectId}/column-sets/{setId}/columns` with `{ name, holds, listId, isRequired, showInReports }` | `ManageStructure` | `200`; `400` `invalidName` or `invalidHolds`; `404`; `409` `columnNameTaken` or `holdsTaken` |
| `POST /projects/{projectId}/column-sets/{setId}/columns/list` with `{ name, choices: [name] }` | `ManageStructure` | `200`, a list made with its choices and a column of it, named as it, all of it or nothing (R53); `400` `invalidName`; `404`; `409` `listNameTaken`, `choiceNameTaken` or `columnNameTaken` |
| `POST /projects/{projectId}/column-sets/{setId}/columns/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |
| `PUT /projects/{projectId}/column-sets/{setId}/columns/{columnId}` with `{ name, isRequired, showInReports }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `columnNameTaken` or `fixedColumn` |
| `GET /projects/{projectId}/column-sets/{setId}/columns/{columnId}/use` | `ManageStructure` | `200` `{ tables, entries }`: how many tables ask it and how many entries hold it; `404` |
| `DELETE /projects/{projectId}/column-sets/{setId}/columns/{columnId}` | `ManageStructure` | `200`; `404`; `409` `fixedColumn` |
| `GET /projects/{projectId}/lists` | `ReadProject` | `200` each list in order, with its choices |
| `POST /projects/{projectId}/lists` with `{ name, choices: [name] }` | `ManageStructure` | `201` its id, all of it or nothing (R53); `400` `invalidName`; `409` `listNameTaken` or `choiceNameTaken` |
| `PUT …/{listId}` with `{ name }`, `DELETE …/{listId}` of `/projects/{projectId}/lists` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `listNameTaken`, or `listInUse` while a column offers it |
| `POST /projects/{projectId}/lists/{listId}/choices` with `{ name }` | `ManageStructure` | `200`; `400` `invalidName`; `404`; `409` `choiceNameTaken` |
| `PUT /projects/{projectId}/lists/{listId}/choices/{choiceId}` with `{ name, isOffered }` | `ManageStructure` | As adding one |
| `POST /projects/{projectId}/lists/{listId}/choices/reorder` with `{ ids }` | `ManageStructure` | `200`; `400` `invalidOrder`; `404` |

Every change also answers `409` `projectFinished` in a finished project. `holds` is `text`, `number`, `money`, `date`, `list`, `entryDate`, `movement`, `account`, `entryAmount`, `description`, `supplier`, `paymentMethod`, `agreement` or `file`.

## Tables

| Table | Holds |
| --- | --- |
| `column_sets` | A project's column sets: name, place |
| `set_columns` | A set's columns: key, name, what it holds, required, printed, place |
| `column_lists` | The list a column offers, a row for each column that holds one |
| `lists`, `list_choices` | A project's lists, and each one's choices: name, whether offered, place |
| `item_tables` | The set each table of an item asks with |

## Rules and where they live

The tests are Go's, in `internal/structure/columns_test.go`, `internal/structure/accepts_test.go`, `internal/structure/configurable_test.go`, `internal/entries/columns_test.go`, `internal/entries/credit_note_test.go` and `internal/entries/expenses_test.go`.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| R7, R11, R47, R60: a new set holds the date, the movement type, the account and the amount; it is renamed, and deleted while no table uses it | `structure.CreateSet`, `structure.DeleteSet` | `TestR193_R7_R11_R47_R60_ANewSetHoldsTheFourFixedColumnsAndIsRenamedAndDeletedWhileNoTableUsesIt` |
| R47, R49, R50, R60: every set kept before has its movement type and its account, a choice has no sign, and no amount moved | `db/migrations/00044_movement_type.sql` | `TestR193_R47_R49_R50_R60_TheMigrationGivesEverySetItsMovementTypeAndItsAccount` |
| AC-41.1, R11, R23, R54: a change to a set reaches every table using it, and no other; a column added goes before the amount while the amount is last | `structure.CreateColumn`, `structure.ColumnsOf` | `TestR193_R11_R23_AChangeToASetReachesEveryTableUsingItAndNoOther`, `TestFR41_AC41_1_BR21_R193_ARequiredColumnIsAskedOfTheItemsOfItsSetWhenSendingUntilItIsRemoved` |
| AC-41.3, R23: a table given its own columns takes a copy of its set under its own name, and no other table changes | `structure.GiveOwnColumns` | `TestAC41_3_R193_R23_ATableGivenItsOwnColumnsChangesAlone` |
| BR-20, R7, R8, R47, R60: every column is removed but the date, the movement type, the account and the amount, which are renamed and moved and change nothing else | `structure.RemoveColumn`, `structure.EditColumn` | `TestR193_R7_R8_R47_R60_BR20_EveryColumnIsRemovedButTheFourFixedOnes` |
| AC-41.2, BR-21: removing a column takes the values kept under it off the entries of every table using the set, each with its History line, which keeps the value as it was | `entries.DeleteColumn` | `TestR193_R7_D2_RemovingAColumnTakesItsValuesOffTheEntriesOfEveryItemUsingItsSet` |
| D2: what an entry keeps in its own place stays on it when its column is removed | `entries.DeleteColumn` | `TestR193_D2_WhatAnEntryKeepsInItsOwnPlaceStaysOnItWhenItsColumnIsRemoved` |
| AC-41.2: before a column is removed, it says how many tables ask it and how many entries hold it | `entries.UseOf` | `TestR193_R7_AColumnSaysHowManyTablesAskItAndHowManyEntriesHoldIt` |
| R60: every set asks the account, and an entry is not sent without it; a draft may wait for it | `entries.refusal` | `TestR193_R60_EverySetAsksTheAccountAndAnEntryIsNotSentWithoutIt` |
| R8: the account is optional like any other column. **Retired by R60**, read the row above | | |
| R47, R48: every entry says its movement type, «إضافة مبلغ» or «سحب مبلغ», its amount typed above zero, and that alone decides whether it is added or taken out | `entries.refusalOfTyped`, `entries.amountOf` | `TestR193_R47_R48_TheMovementTypeDecidesTheTotalsDirectionAndEveryEntrySaysIt`, `TestR129_R193_R47_TheMovementTypeDecidesInOrOutAndAMovementNamesIt` |
| R53: a list is made with its choices, and a column of it where the columns are, all of it or nothing | `structure.CreateList`, `structure.CreateListColumn` | `TestR193_R53_AListIsMadeWithItsChoicesWhereItsColumnIsAddedOrNothingIs` |
| R8, R10: a set has one column of each fact of the entry, and any number of values | `structure.CreateColumn` | `TestR193_R8_R10_ASetTakesOneColumnOfEachFactOfTheEntryAndAnyNumberOfValues` |
| A column is refused for its name, for one the set has, or for what it holds | `structure.CreateColumn`, `structure.EditColumn` | `TestUC013_R193_AColumnIsRefusedForItsNameOrWhatItHolds` |
| What a column holds never changes (BR-21) | `structure.EditColumn`; no request carries it | `TestR193_R7_R8_R47_R60_BR20_EveryColumnIsRemovedButTheFourFixedOnes` |
| BR-20, AC-41.2: an order names every column of the set exactly once, the fixed ones too | `structure.ReorderColumns` | `TestBR20_AC41_2_AnOrderNamesEveryColumnOfTheSetExactlyOnce` |
| R9, D4: a list and its choices are the project's; a choice is renamed, stopped and offered again, never deleted; a list a column offers is not deleted | `structure.CreateList`, `structure.EditChoice`, `structure.DeleteList` | `TestR193_R9_R49_R53_AProjectsListAndItsChoicesAreTheProjects` |
| R4, R49: a list's choice moves no amount, whatever it is called, and one not offered is refused | `structure.Column.Accepts` | `TestR193_R49_R4_AListsChoiceMovesNoAmountAndOneNotOfferedIsRefused` |
| redix-api #129: the sign of a list's choice decides the direction of an amount, one signed list in a set. **Retired by R49**, read R47 and R48 above | | |
| redix-api #129, R5: a value fits its column or is refused naming it; an entry keeps the id of the choice chosen, and a choice's name is refused | `structure.Column.Accepts` | `TestRow346_R193_R15_AColumnAcceptsWhatItHolds`, `TestFR41_R129_R5_AValueFitsItsColumnOrIsRefusedNamingIt` |
| R15, R20: nothing of a template is written in the code: no column's key, and no table, column or list by its name, but what a new project starts with | The whole code | `TestR193_R15_R20_NothingOfATemplateIsWrittenInTheCode` |
| BR-26, R4: an issued report keeps its own copy of its columns, whatever becomes of them after | `reports.Issue` | `TestBR26_R193_R4_AKeptReportIsAnsweredAsItWasIssuedWithItsOwnCopyOfItsColumns` |
| BR-33: everyone with access reads, only whoever holds `ManageStructure` changes, one project's route never reaches another's, and a finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes`, `structure.setIn`, `structure.listIn` | `TestBR33_AC04_1_WhoReadsAndChangesSetsAndListsOfTheirProjectAloneWhileItIsNotFinished` |
| Every change is a line of the History | `structure.change` | `TestUC069_EveryChangeToTheStructureIsInTheHistory` |
| AC-41.1 to AC-41.3 as «نموذج» and «كل البنود» asked them, FR-38's default columns of a type: **retired** (redix-api #193 R11), read the rows above | | |

## On the web: Column sets, Columns and Lists (redix-api #174, #193)

Column sets and Lists are the app's two screens as tabs of the side menu, for whoever shapes the structure: a new one, gray in a finished project, then each set with how many columns it has and items use it, or each list with its choices. A row opens in the details panel with Open, Rename and Delete. Open shows its columns or its choices in their own tab, moved by dragging or with Alt+Up and Alt+Down. The columns page says how many tables use the set, and adds a column by one press: a part of the entry, those the set has already gray, or one of the project's lists; a value asks its name, and a new list its name and its choices, right there (R45, R51 to R53, R59). A column's name is renamed where it stands, and «إلزامي» and «في التقارير» are ticks on its row (R56). Under the columns, the table as a report prints it: an amount added, and one taken out (R55). Removing a column asks first, saying what goes and what stays. A choice asks its name, and is stopped and offered again. A form that asks a table's columns - Add item, Add table, Edit, a contract - makes a set too, named after the table or the item, whose columns open in their own tab beside the form (R46, R57, R58). The pages are in `go-backend/web` (`shape.go`, `columns.go`, `choices.go` and their templates).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/columnSets`, `GET /tab/lists` | A project's sets, or its lists | `200` the tab's content; out of the menu without ManageStructure |
| `GET /details/named/{kind}/{id}` | A set or a list in the details panel; `?asking=rename` or `delete`; `id` `new` for a new one | `200` the panel or its form; `404` without ManageStructure, or for one the project does not hold |
| `POST /named/{kind}/new/add`, `…/{id}/rename`, `…/{id}/delete` | Keeps a new set or list, its name, or deletes it | `200` it in the panel with its tab beside it, or the form or the panel saying why not; `403` without ManageStructure; `404` for an action there is none of |
| `GET /tab/setColumns?set={id}`, `GET /tab/listChoices?list={id}` | A set's columns, or a list's choices | `200` the tab's content; its title only for one the project does not hold |
| `GET /column-set/{set}?adding=`, `?naming=`, `?deleting=` | The page alone, with a new value's or a new list's form open, a column's name asked, or its delete asked first; the form a table is asked in, beside it, keeps what is typed (R57) | `200` the page; `403` without ManageStructure; `404` for a set the project does not hold |
| `POST /column-set/{set}/new/add`, `POST /column-set/{set}/list`, `POST /column-set/{set}/{id}/edit`, `…/{id}/delete`, `POST /column-set/{set}/reorder` | Keeps a column, a new list with its column, a column's name and ticks, deletes one, or keeps their order | `200` the page, or it saying why not; `403`; `404` as above |
| `GET /set-field`, `POST /set-field` | A form's choice of columns asking a new set's name, or the set kept and chosen, its columns' tab beside it | `200` the field, or it saying why not; `403` without ManageStructure |
| `GET /list-choice` | One more choice of a new list | `200` its field |
| `GET /details/list/{list}/{id}` | A choice in the details panel, or its form | As above |
| `POST /list/{list}/new/add`, `…/{id}/edit`, `…/{id}/stop`, `…/{id}/offer`, `POST /list/{list}/reorder` | Keeps a choice, stops it, offers it again, or keeps their order | As above |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Column sets and lists are made, renamed and deleted as the app's, refused over a name taken or while in use (R9, R11) | `structure.CreateSet`, `CreateList` and their like | `TestWeb_R193_R11_R9_ColumnSetsAndListsAreMadeRenamedAndDeleted` |
| A set's columns list as the app's page, the four fixed ones marked, with what adds a column, the table as printed and how many tables use it (R45, R51, R55, R56, R59) | `structure.ColumnsIn`, `web.setShown` | `TestWeb_R174_UC013_R193_R45_ColumnsListAsTheAppsPage` |
| One press adds a column; its name and its ticks change on its row; Delete asked first, naming what goes and what stays; the order kept, refused when it is not exactly the set's columns (AC-41.1, AC-41.2, BR-20, BR-21, R51, R52, R56) | `structure.CreateColumn`, `EditColumn`, `entries.DeleteColumn`, `structure.ReorderColumns` | `TestWeb_R174_UC013_R193_R51_R52_R56_AColumnIsAddedRenamedSwitchedAndDeletedInItsPage` |
| A list is made with its choices where its column is added, or nothing is (R53) | `structure.CreateListColumn` | `TestWeb_R193_R53_AListIsMadeWithItsChoicesWhereItsColumnIsAdded` |
| A set is added where a table is asked its columns, named as the table, else its item, and chosen, its columns' tab beside the form (R46, R57, R58) | `web.site.setField` | `TestWeb_R193_R46_R57_R58_ASetIsAddedWhereATableIsAskedItsColumns` |
| A list's choices are added, changed, stopped and offered again as the app's (R9, D4) | `structure.CreateChoice`, `EditChoice`, `ReorderChoices` | `TestWeb_R193_R9_AListsChoicesAreAddedChangedStoppedAndOffered` |
| A table chooses its set, or takes its own columns (R23, AC-41.3) | `contracts.EditTable`, `structure.GiveOwnColumns` | `TestWeb_R193_R22_R23_R24_ATableIsAddedChangedMovedAndRemovedAsTheAppsDialogs` |
| Columns are for whoever shapes the structure; a finished project shows them without handles and changes nothing (AC-04.1); a failing database answers 500 | `web.site.keepColumn`, `web.site.reorderColumns` | `TestWeb_R174_UC013_ColumnsAreForWhoeverShapesTheStructure` |
