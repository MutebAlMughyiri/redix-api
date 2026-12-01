[Documentation](../README.md) › UC-074

# UC-074: Templates, each manager's own

**What it is for:** starting a project from tables already shaped. A manager saves a project's tables and columns as a template of their own, or makes one from the default, shapes it on the structure's own screens, and starts a new project from it; nobody else sees it.
**Who uses it:** anyone signed in keeps templates of their own; saving a project as one needs Shape the structure (`ManageStructure`) in it; the default template is everyone's to read and the admin's alone to shape (Q5, D6).
**Issue:** redix-api #111 "Private templates per project manager". The design: https://claude.ai/artifact/FnVCK91ytzfMfXp8LKJX2V (private to the owner's Claude account).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /templates` | A working session | `200` the default, then the caller's templates by name, each `{ id, name, isDefault, mayShape, categories, items }` |
| `POST /templates` `{ name }` | A working session | `201` a template copied from the default; `400` `invalidName`; `409` `templateNameTaken` |
| `POST /projects/{projectId}/save-as-template` `{ name }` | `ManageStructure` | `201` the template, its tables and columns copied from the project; `400`, `409` as above |
| `PUT /templates/{templateId}` `{ name }` | Its maker | `200`; `404` for anyone else; `400`, `409` as above |
| `DELETE /templates/{templateId}` | Its maker | `200`, the template erased; `404` for anyone else; `409` `templateInUse` while a registration waiting for the admin starts from it |

A template is shaped through the structure's routes, `/projects/{templateId}/...`, which serve it unchanged (D2).

## What a template is

A hidden project (`projects.is_template` = 1), as the default already is, named by a row of `templates` that says who made it. It holds what a project's tables are made of: the default columns, the active categories with their active items, each item's subgroups and columns. Never payment methods, suppliers, entries, contracts or balances (R10, the owner, 1 Dec 2026). It is unlinked: changing the template or the project it came from changes nothing in the other (R12).

`structure.CopyInto` is the one copy: Save as template copies a project into a new template, New template copies the default, and an approved project copies the template its registration chose. `structure.Erase` removes what it wrote: a deleted template is erased, its tables, columns, permissions and hidden project gone, and only its History lines stay (the owner, 2 Dec 2026, D7).

A registration keeps its choice of template as a row of `project_structure_sources` until the admin approves or rejects it; the row then goes, so it never outlives its use, and while it is there the template is not deleted (D5).

## Rules

| Rule | Where | Proven by |
| --- | --- | --- |
| A template is its maker's alone: another person, a member of the project it came from and the admin neither list nor reach it; it never shows as a project; it is unlinked from its project (redix-api #111 R2, R3, R12) | `templates.ListOf`, `templates.ownTemplate`, `projects.List` | `TestR111_R2_R3_R12_ASavedTemplateIsItsMakersAloneAndUnlinked` |
| A template holds the tables and columns alone, never payment methods or suppliers (AC-05.2, R10) | `structure.CopyInto` | `TestR111_R10_ATemplateHoldsTheTablesAndColumnsAlone`, `TestFR05_R111_ATemplateGivesItsActiveTablesAndColumnsAndNoPaymentMethod` |
| A new project starts from the default or one of its maker's templates, and copies its tables alone; an earlier project or another person's template is refused `unknownSource` (FR-05, D1, R4) | `projects.Create`, `templates.IsTemplateOf` | `TestR111_D1_R4_ANewProjectStartsFromTheDefaultOrTheMakersTemplateOnly` |
| A template is made, renamed and deleted by its maker, a name refused `invalidName` or `templateNameTaken`; deleted, it is erased and only its History lines stay (R5, G6, D7) | `templates.Make`, `templates.Rename`, `templates.Delete`, `structure.Erase` | `TestR111_R5_G6_ATemplateIsMadeRenamedAndDeletedByItsMaker` |
| A template a waiting registration starts from is refused deletion `templateInUse`; once the admin decides, it can go (D5) | `templates.Delete`, `projects.decideProject` | `TestR111_D5_ATemplateAWaitingRegistrationStartsFromIsKept` |
| The default is everyone's to read and the admin's alone to shape, and no project list shows it (Q5, D6) | `access.Access.Holds`, `projects.List` | `TestR111_Q5_D6_TheDefaultIsEveryonesToReadAndTheAdminsToShape` |
| Deleting a column removes it at once with its values on the entries, each with its History line (AC-41.2, BR-21, R6, R13) | `entries.DeleteItemColumn`, `entries.DeleteTemplateColumn` | `TestR111_R6_R13_DeletingAColumnTakesItsValuesOffTheEntriesWithTheirHistory`, `TestR111_R6_ATemplateColumnDeletedForAllItemsTakesTheirValuesOff` |

## In the app and on the web

| Where | What |
| --- | --- |
| The app's Shared settings, Templates | The default, «القالب الافتراضي، للجميع», then the user's own, each with its counts; a tap opens it on the structure's screens; ⋮ renames the user's own; a swipe deletes it, asking in its own words |
| The app's Project info, the name's ⋮ | Save as template, for whoever shapes the structure: the project's name offered, the note saying what a template keeps |
| New project, signed in, in the app and on the web | Copy categories and items from: the default, then the user's templates; never an earlier project |
| A column's swipe in the app | Asks once, naming how many entries lose its value (`GET /projects/{projectId}/items/{itemId}/columns/{columnId}/values-count`) |
