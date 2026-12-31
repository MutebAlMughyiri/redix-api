[Documentation](../README.md) › UC-073

# UC-073: Archive a project and retrieve it

**What it is for:** keeping the whole project in one file and putting it back. «أرشفة المشروع» hands over every row of the project with its id and times, its History among them; «استرجاع المشروع» makes the project what such a file holds, after showing what will change.
**Who uses it:** whoever holds `ArchiveProject` to archive and `RetrieveProject` to retrieve, which the release 1 baseline (00074) gave every holder of the retired `ManageProjectFiles` and whoever registers or starts a project holds (D2, redix-api #208 R3).
**Issue:** redix-api #130 "UC-073: Archive a project to one file, and retrieve it over the project"; it replaced #115 and #114, the export and import of settings. UC-073, since the app's UC-072 is the launcher's. The design: https://claude.ai/artifact/PriQGhLBP9V2437o8Fcu9n (private to the owner's Claude account).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/archive/json` | `ArchiveProject` | `200` the archive, `application/json`; a History line, Archive, in the taker's name; `403` |
| `POST /projects/{projectId}/retrieve?preview=true`, the archive as a form's `file` | `RetrieveProject` | `200` `{ archivedAt, archivedBy, now, after }`, each of `now` and `after` counting `entries`, `contracts`, `accounts`, `suppliers`, `items` and `attachments`; the refusals below; nothing saved |
| `POST /projects/{projectId}/retrieve` | `RetrieveProject` | `200` `{ archivedAt, after }`; `400` `notAnArchive`, `newerArchive`; `409` `archiveOfAnotherProject` with the archive's project under `project`, `archiveDoesNotFit`, `projectFinished`; `403` |

## The file

One JSON file. The app names it «{project} - أرشيف {yyyy-MM-dd HH.mm}.json» (`projects.archiveFileName`).

```
{ "format": "redix.archive", "version": 1, "release": 9,
  "project": { "id": "…", "name": "مشروع A" },
  "archivedAt": "2026-11-18T18:15:04.1234567Z", "archivedBy": { "id": "…", "name": "A" },
  "tables": { "entries": [ { "id": "…", "number": 1, "amount": 1000, "created_at": "…", … } ],
              "attachments": [ { "id": "…", "file_name": "فاتورة.jpg", "storage_path": "<project id>/<attachment id>.jpg", "sha256": "…", … } ],
              …, "history": [ … ] } }
```

`release` is the migration the database stood at. Each table is listed by its own name, each row by its own column names, each value as stored: text as text, whole numbers as whole numbers, money in halalas, a column holding JSON as its text (D4). A bill or a PDF is its attachment's row, its file's name and storage path; the file itself stays in the storage whose base the server's configuration names (`Attachments__Folder`, a bucket's address once files move there), and is never inside the archive (the owner, 18 Nov 2026).

## What a retrieve replaces

`archive.tables` lists every table holding a project's rows, each after the tables its rows name, with the condition finding the project's rows in it. A retrieve empties the retrieved ones in the reverse order, then fills them in this one, in one transaction (D5).

| Group | Tables | Retrieve |
| --- | --- | --- |
| The project's own | `units`, `categories`, `items`, `item_categories`, `project_columns`, `column_choices`, `item_tables`, `table_columns`, `accounts`, `account_custodians`, `payment_methods`, `payment_method_accounts`, `suppliers`, `contracts`, `unticked_tables`, `attachments`, `contract_attachments`, `documents`, `entries`, `entry_tables`, `entry_accounts`, `entry_payment_methods`, `entry_suppliers`, `entry_attachments`, `entry_decisions`, `transfers`, `reconciliations`, `reconciliation_balances`, `notifications`, `notification_entries`, `notification_requests`: 31 | Replaced, each row as it was |
| What happened | `history`, `periodic_reports` | Stay: History is never deleted (AC-21.1), an issued report is on paper |
| The project and who belongs | `projects` with its entry counter, `project_time_zones`, `project_permissions`, `project_role_names`, `inactive_members`, `permission_requests` | Stay: a removed member is never let back in, the person retrieving keeps their access, no entry number is given twice |
| Shared | `users`, `devices`, `sent_codes`, `google_codes`, `system_permissions`, `user_default_projects`, `config_values`, `translation_keys`, `translations`, `goose_db_version`, `sqlite_sequence`, the lookups | Never in an archive |

## How it retrieves

1. The file is read: one that is not JSON, or names another format or version, is `notAnArchive`; an archive of another project is `archiveOfAnotherProject`; one of a newer release than the server's is `newerArchive`.
2. A scratch database in memory is made at the archive's release by the server's own migrations, checking no foreign key, and filled with the archive's rows; a table, a column or a value its release does not hold is `notAnArchive`. The migrations still to run then bring it, rows and all, to the server's release; rows they cannot bring up are `archiveDoesNotFit` (D7). A row of another project, or one naming a row of the project the archive does not hold, as an entry's line on another project's account, is `notAnArchive`: only an archive edited by hand holds one (findings row 696).
3. A preview answers here.
4. One transaction empties the tables `archive.tables` marks retrieved of the project's rows and fills them with the archive's, only names the schema gives reaching a statement; a row naming what this server lacks, such as a person, is `archiveDoesNotFit`, and nothing is saved. A History line, Retrieve, names when the archive was taken and by whom (`ArchivedAt`, `ArchivedByUserId`). The History net lets the rows of a retrieve pass under it (D9).
5. No file is written or removed: the storage keeps every file an archive may name.

«سجل المشروع» shows the two lines under «المشروع»: `archived`, and `retrieved` with the archive's moment under `about`.

## Rules

| Rule | Where | Proven by |
| --- | --- | --- |
| AC-58.1: an archive is one JSON file of every row of the project's tables `archive.tables` lists, as stored, a bill or a PDF as its attachment's row; taking it writes an Archive line in the taker's name | `archive.Routes.archive` | `ArchiveAndRetrieveAProjectTest.anArchiveHoldsEveryRowOfTheProjectAndNamesWhoTookIt` |
| AC-58.2: a preview answers when and by whom the archive was taken and seven counts now and after, and changes nothing | `archive.Routes.retrieve` | `ArchiveAndRetrieveAProjectTest.aPreviewCountsWhatTheProjectHoldsNowAndAfterAndChangesNothing` |
| AC-58.3, AC-58.4, AC-58.9: a retrieve makes the tables `archive.tables` marks retrieved the archive's again, and keeps History, the issued reports, the entry counter and the members; «سجل المشروع» says it was retrieved | `archive.override`, `archive.tables` | `ArchiveAndRetrieveAProjectTest.aRetrieveMakesTheProjectItsArchiveAgain`, `ArchiveAndRetrieveAProjectTest.aRetrieveKeepsTheHistoryTheIssuedReportsAndTheMembers` |
| AC-58.5: a file that is no archive, of a newer release, or naming a person the server lacks is refused, and nothing is saved | `archive.opened`, `archive.broughtUp`, `archive.override` | `ArchiveAndRetrieveAProjectTest.aFileThatIsNoArchiveOrOfANewerReleaseIsRefusedAndNothingIsSaved` |
| AC-58.5, R12: another project's archive is refused, naming that project | `archive.Routes.retrieve` | `ArchiveAndRetrieveAProjectTest.anotherProjectsArchiveIsRefusedNamingThatProject` |
| AC-58.5, R17: a finished project is archived, never retrieved | `archive.Map` | `ArchiveAndRetrieveAProjectTest.aFinishedProjectIsArchivedButNeverRetrieved` |
| AC-58.6: an archive of an earlier release is brought up by the server's migrations, every table as it was, and retrieves; one of a release before column sets is refused `archiveDoesNotFit` (redix-api #193 D16) | `db.OpenScratch`, `archive.broughtUp` | `ArchiveAndRetrieveAProjectTest.anArchiveOfAReleaseBeforeTheProjectsOwnColumnsDoesNotFitAndNothingIsSaved` |
| AC-58.7: every table of the database is the project's own, kept, or shared with its reason; the server refuses to start on a table placed in neither, naming it | `archive.tables`, `archive.shared`, `archive.Placed` in `cmd/server` | every suite: each starts the server on a fresh database |
| AC-58.8: without its own permission neither the archive, the retrieve nor UC-071's export and import answers (redix-api #208 R3) | `archive.Map`, `projectfile.Map` | `ArchiveAndRetrieveAProjectTest.withoutTheirPermissionsNeitherTheArchiveNorTheRetrieveAnswers` |
| R18 (redix-api #225 row 585): someone with a table unticked neither takes the archive nor previews or retrieves one, `403`, since an archive holds every entry and a retrieve replaces them; Archive and Retrieve stand gray saying «يحتاج رؤية كل الجداول», on the app and the web | `archive.Map` (`access.Whole`), the web's `page.wholeLacking` and `page.wholeRefusal`, the app's `Project.wholeLacking` and `Project.wholeRefusal` | `ArchiveAndRetrieveAProjectTest.someoneWithATableUntickedNeitherTakesTheArchiveNorRetrievesOne` |
| Findings row 696: an archive edited by hand to hold a row of another project, or a row naming one it does not hold, is refused `notAnArchive`, and nothing is saved | `archive.ownRowsOnly` | `ArchiveAndRetrieveAProjectTest.anArchiveEditedToPointAtAnotherProjectsAccountIsRefusedAndNothingIsSaved` |
| redix-api #141 D1: the database failing at any call of the archive or the retrieve answers 500 and changes nothing | `archive` | - |

## On the web: Archive and Retrieve (redix-api #175 D3)

Archive and Retrieve stand in More info under Close the project, as they do on the app's More info, each gray without its own permission (redix-api #208 R1); Retrieve is gray in a finished project too (the owner, 8 Dec 2026). Archive hands the project's archive over at once, as the app's button hands it to the phone, through `archive.Take`, the rule `GET /projects/{id}/archive/json` runs, named as the app names it, «{project} - أرشيف {date time}» by the project's clock. Retrieve opens its tab: choosing an archive asks `archive.Retrieve` what retrieving it would do, the preview `POST /projects/{id}/retrieve?preview=true` answers, which the tab shows as the app's question does - when it was taken and by whom, each part now and after, what stays - with Retrieve, which sends the same file again and retrieves it, saying when the archive was taken and how many entries the project holds now. A file that is no archive, one of another project, naming it, or of a newer release is refused in the app's words, and a finished project retrieves nothing, its file gray (R17). Its pages are in `go-backend/web` (`project_files.go`, `project_files.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /project-file/archive` | The project's archive | `200` the file; `404` without `ArchiveProject`, or with no project open |
| `GET /tab/retrieve` | Retrieve | `200` the tab's content |
| `POST /retrieve/preview` | What retrieving the form's `file` would do | `200` the preview asking to retrieve it, or why not; `403` without `RetrieveProject`; `404` with no project open |
| `POST /retrieve/archive` | Retrieves the form's `file` | `200` Retrieve saying what it retrieved, or why not; `403` without `RetrieveProject`; `404` with no project open |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Archive hands the archive over with a History line; Retrieve previews an archive, then retrieves it, refusing one that is no archive or another project's, and nothing in a finished project; each is gray for whoever lacks its permission (redix-api #208 R1, AC-58.1, AC-58.2, AC-58.3, AC-58.5, AC-58.8, R17) | `archive.Take`, `archive.Retrieve` | `redixweb.ProjectFilesTest.archiveHandsTheProjectsFileOverAndRetrievePreviewsItThenRetrievesItTheHistorySayingWhenItWasTaken` |
