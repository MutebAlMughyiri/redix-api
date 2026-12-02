[Documentation](../README.md) › UC-016

# UC-016: Manage partners

**What it is for:** keeping the list of a project's partners, who can then receive capital movements, and linking each to their own login, which says whose account the partner is and gives no sight of capital (redix-api #106).
**Who uses it:** whoever holds `ManageSettings` in the project, which is Finance. Each person reads the partners whose tables are ticked for them on their Permissions (UC-009) - every one until unticked -; whoever manages the users all of them, and a partner always their own (the owner, 24 Nov 2026, redix-api #184).
**Issue:** redix-api #34; the app side is redix-app #35.

## How it fits together

A partner belongs to one project (BR-33), so someone who is a partner in two projects has two rows. A row of `partner_users` is the login whose capital this is, and no row means a partner with no login, as partner C who withdrew; the answer's `userId` is empty then. The row points at the login, so the database refuses one that names nobody (findings row 214), and a unique index holds one login to one partner in a project. A deleted partner's row goes with the delete, so the login may be another partner's.

Who sees a partner is their table's tick on each person's Permissions (redix-api #184), a partner always seeing their own by this link, so an accountant who sees the figures is never taken for a partner. Partners are not copied from an earlier project, because only the structure is (AC-05.2).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/partners` | `ReadProject` | `200` in their tables' order, as `{ id, name, userId, userName, mayDelete, othersDrafts, myDrafts }`: `othersDrafts` names whoever else holds a draft naming the partner, told only to whoever holds `ManageSettings` (BR-42, findings row 203), and `myDrafts` lists the caller's own drafts naming them, with their date and amount, deleted partners left out: to whoever each partner's table is ticked for (#184). `userId` and `userName` are empty for a partner with no login |
| `POST /projects/{projectId}/partners` with `{ name, userId }` | `ManageSettings` | `200`, a table of the project's one capital item; `400` `invalidName`, `itemNotOffered` (that item is disabled or no longer of capital), `unknownUser` or `userTaken` |
| `PUT /projects/{projectId}/partners/{id}` with `{ name, userId }` | `ManageSettings` | The same, but for the item; `404`, also for a deleted partner |
| `GET /projects/{projectId}/partners/history?partner=&mine=&before=&text=` | `ReadProject` | `200` a page of the partners' history (redix-app #101): partners added, changed, given or losing an account, deleted; capital movements approved (one removed by redix-api #119 leaves it); newest first, 50 a page, only partners the caller sees (BR-31); `text` keeps the lines whose partner, account, who did it, the name it had, the login or the amount hold it, Arabic spelling read alike (redix-app #104); `400` `unknownPartner` for one not seen |
| `DELETE /projects/{projectId}/partners/{id}` | `ManageSettings` | `200` deletes softly (redix-api #100); `404`, also once deleted; `409` `partnerNotDeletable` unless their capital is 0, nothing waiting or rejected names them and no one else's draft does (findings row 199). The caller's own drafts naming them are deleted with them, so only when the caller also holds `DeleteEntries` (findings row 202) |

**A partner is a table (redix-api #109).** Each partner is a table of a capital item of the structure, رأس المال, as a contract is a table of its item: Add entry lists رأس المال with its partners under it, its report and its sheet are a table per partner, and its percentages give each one's share (BR-05).

`userId` is left out for a partner with no login, which also takes a login away. Every change also answers `409` `projectFinished` in a finished project.

## Tables

| Table | Holds |
| --- | --- |
| `Partners` | Each project's partners, and `IsDeleted` once deleted softly (redix-api #100) |
| `partner_users` | Each kept partner's own login, for those who have one (findings row 214) |

## Rules and where they live

Each test named without `Test` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/<Class>.<name>`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A partner is added by name, with no login | `partners.Routes.add` | `TestUC016_FinanceAddsPartnersByNameWithNoLoginAndTheyShowInTheOrderAdded` |
| A partner is linked to their login (BR-31) | `partners.linkTo`, `partners.refusalOfLogin` | `TestUC016_BR31_R214_AnEditRenamesAPartnerAndSetsChangesAndTakesTheirLogin` |
| A partner's login is a row of its own, which taking it away removes, and the database refuses one naming nobody (findings row 214) | `partners.linkTo`, `partner_users` | `TestUC016_BR31_R214_AnEditRenamesAPartnerAndSetsChangesAndTakesTheirLogin`, `TestUC016_BR33_R214_ALoginIsSomeoneInTheProjectAndOnePartnersInItButMayBeAnothersInAnotherProject`, `TestUC016_FinanceAddsPartnersByNameWithNoLoginAndTheyShowInTheOrderAdded` |
| A deleted partner's login may be another partner's in the project | `partners.Routes.delete` | `TestUC100_APartnerAtZeroCapitalIsDeletedSoftlyTheirMovementsAndHistoryStayAndTheirLoginIsFree` |
| Partners show in the order added | `partners.Routes.list` | `TestUC016_FinanceAddsPartnersByNameWithNoLoginAndTheyShowInTheOrderAdded` |
| An edit renames a partner and sets or takes away their login | `partners.Routes.edit` | `TestUC016_BR31_R214_AnEditRenamesAPartnerAndSetsChangesAndTakesTheirLogin` |
| A partner needs a name of 1 to 100 characters | `partners.Create` | `TestUC016_APartnerNeedsANameOfAtMost100Characters` |
| A login must be in the project (BR-33) | `partners.refusalOfLogin` | `TestUC016_BR33_R214_ALoginIsSomeoneInTheProjectAndOnePartnersInItButMayBeAnothersInAnotherProject` |
| A login is one partner in a project, also in the database, and any number have none | `partners.refusalOfLogin`, the unique index `ix_partner_users_project_id_user_id` | `TestUC016_BR33_R214_ALoginIsSomeoneInTheProjectAndOnePartnersInItButMayBeAnothersInAnotherProject` |
| One login may be a partner in two projects (BR-33) | The unique index `ix_partner_users_project_id_user_id`, per project | `TestUC016_BR33_R214_ALoginIsSomeoneInTheProjectAndOnePartnersInItButMayBeAnothersInAnotherProject` |
| BR-31, #184: someone reads the partners whose tables are ticked for them and none of the others, refused one by name; a partner's own login always sees their own | `access.Access.Sees`, `partners.ListOf` | `TestUC101_BR31_SomeoneReadsTheLinesOfThePartnersTickedForThemAndNoneOfTheOthers`, `TestR184_APartnerIsATableTickedForEachPersonButManagersAndThePartnerThemselvesAlwaysSeeIt` |
| redix-api #106: a partner is added by name to the project's one capital item, which nobody chooses; none is added while it is disabled | `partners.Routes.add` | `TestUC106_NoPartnerIsAddedWhileTheProjectsCapitalItemIsDisabled` |
| Every partner shows to whoever their table is ticked for, every one until unticked (BR-31, #184) | `partners.ListOf` | `TestUC016_FinanceAddsPartnersByNameWithNoLoginAndTheyShowInTheOrderAdded` |
| redix-api #109: partners may be declared by name when a project is created or registered (`partners` in `POST /projects` and `POST /projects/register`), an unacceptable name answering `invalidName`; once the project is approved they become tables of its first capital item, رأس المال, in the order typed | `projects.declaredPartners`, `structure.Copy` | `TestUC109_PartnersDeclaredWithANewProjectBecomeTablesOfItsRasAlMalInTheirOrderOnceApproved` |
| redix-api #109: a partner is a table of the capital item, last among its tables, and the tables are put in order like any item's | `partners.Routes.add`, `structure.NextTablePlace`, `structure.Routes.reorderTables` | `TestR109_R101_R184_PartnersAreTheTablesOfRasAlMalInTheirOrderForWhoeverTheyAreTickedFor` |
| redix-api #100: a partner at zero capital that nothing unapproved names is deleted softly: they leave Partners, Add entry, the item's tables and the capital lines, their movements stay in the entries, reports and History, and their account is free; one with capital or something waiting is not, and the list says which | `partners.Routes.delete`, `DeletableAsync`, `structure.change.keptPartnersIn` | `TestUC100_APartnerAtZeroCapitalIsDeletedSoftlyTheirMovementsAndHistoryStayAndTheirLoginIsFree`, `TestUC100_APartnerWithCapitalOrAMovementWaitingIsNotDeletedAndOneNeverUsedIs` |
| redix-app #101: the partners' history lists partner actions and approved capital movements, one partner's or what I did, only partners the caller sees; adding and changing a partner write History rows; paging is `HistoryPage`, shared with the accounts' history | `PartnerHistory`, `HistoryPage` | `TestUC101_EachPartnerActionAndApprovedCapitalMovementIsALineNewestFirst`, `TestUC101_AddingAPartnerRecordsThePartnerAndTheirLoginAlone`, `TestUC101_OnePartnersLinesAreKeptAlone`, `TestUC101_BR31_SomeoneReadsTheLinesOfThePartnersTickedForThemAndNoneOfTheOthers`, `TestR104_WhatWasTypedKeepsTheLinesWhosePartnerOrAmountHoldItWhicheverWayArabicIsSpelled` |
| Findings row 214: a login given, changed or taken in an edit is a line of its own, read from `partner_users`; the login given when a partner is added is part of the partner's added line, which names no login, as `entries.partnerLine.Login` says; rows written before keep reading as they did | `entries.Routes.partnerHistory`, `partners.Routes.add`, `Edit` | `TestR214_APartnerAddedWithALoginIsOneLineAndTakingTheLoginAwayIsALineWithNone`, `TestUC101_EachPartnerActionAndApprovedCapitalMovementIsALineNewestFirst` |
| Only Finance changes partners | `access.ManageSettings` | `TestUC016_BR33_AC04_1_OnlyFinanceChangesTheProjectsOwnPartnersWhileItIsNotFinished` |
| One project's partners are never another's (BR-33) | `access.Gate.Needs`, `partners.kept` | `TestUC016_BR33_AC04_1_OnlyFinanceChangesTheProjectsOwnPartnersWhileItIsNotFinished` |
| A project takes no partner from its template, only those it was registered with (AC-05.2, redix-api #111 R10) | `structure.CopyInto` copies only tables and columns | `TestR111_R10_ATemplateHoldsTheTablesAndColumnsAlone` |
| A finished project refuses every change and stays readable (AC-04.1) | `access.Gate.Changes` | `TestUC016_BR33_AC04_1_OnlyFinanceChangesTheProjectsOwnPartnersWhileItIsNotFinished` |
| Findings row 199: someone else's draft keeps a partner from being deleted and says whose; the caller's own drafts are deleted with them | `partners.deletable`, `partners.Routes.delete` | `TestRow199_SomeoneElsesDraftHoldsThePartnerAndSaysWhoseWhileTheCallersOwnDraftsGoWithThem` |
| Findings row 202: a delete that would take the caller's own drafts needs `DeleteEntries` too | `partners.deletable` | `TestRow202_ADeleteThatTakesTheCallersOwnDraftsNeedsDeleteEntriesTooWhileOneWithNoDraftOfTheirsDoesNot` |
| Findings row 203, BR-42: whose draft names a partner is told only to whoever holds `ManageSettings` | `partners.Routes.list` | `TestRow203_WhoseDraftNamesAPartnerIsToldOnlyToWhoeverMayDeletePartners` |
| FR-27, BR-05: each partner's share is worked out from the balances, never typed, and the shares add up to 100 | `partners.Routes.capital` | `TestFR25_FR27_BR05_AC25_2_AC27_1_EachBalanceIsItsMovementsAndTheSharesAddUpTo100` |

## On the web: Partners (redix-api #169)

The web's Partners is the app's screen in the shell: the capital total from `partners.Capital`, the function `GET /projects/{id}/capital` calls too, everyone who reads the project seeing it; then each partner the person sees (BR-31), the largest balance first, with their login - or that they have none, from `partners.ListOf`, the function `GET /projects/{id}/partners` calls too - their share, written to ten decimals as the app writes it, and their balance. A row opens the partner in the details panel: their balance and share, and what may be done to them. Their movements are not listed there: Expenses and Revenue show them in the capital item's tables, where a movement opens in its entry's panel with its receipt handed over, its picture shown when it is one (the owner, 23 Nov 2026, findings row 330; #175 D3). Whoever manages the project's settings adds a partner from the head and edits or deletes one in the panel, as the app's dialogs ask: the name and their own login among the members, kept through `partners.Create` and `partners.Edit`; Delete asked first, gray with its reason while the partner holds capital or waits, through `partners.Delete` - the rules `POST`, `PUT` and `DELETE /projects/{id}/partners…` call too. History («السجل») opens the partner history in a tab, from `entries.PartnerHistoryOf`, the function `GET /projects/{id}/partners/history` calls too: each line as the app's says it, an approved movement's saying who approved it, for the partners the person sees, searched and narrowed by partner and person, with Show more. Its pages are in `go-backend/web` (`partners.go`, `partners.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/partners` | Partners, with the capital total | `200` the tab's content |
| `GET /details/partner/new`, `GET /details/partner/{id}?asking=edit` | New partner's or Edit's form in the details panel; `?asking=delete` asks before Delete | `200` the form; `404` without ManageSettings |
| `POST /partner`, `POST /partner/{id}/edit`, `POST /partner/{id}/delete` | Keeps the form (`name`, `login`), or deletes the partner | `200` the panel showing the partner, or that they were deleted, Partners beside it; or the panel saying why not; `403` without ManageSettings; `404` for an action there is none of |
| `GET /tab/partnerHistory?text=&partner=&by=` | The partner history, in its tab | `200` the tab's content; a partner the person does not see lists nothing |
| `GET /partner-history?before=&text=&partner=&by=` | The next page of the partner history | `200` its lines, with Show more again while there is more |
| `GET /details/partner/{id}` | A partner in the details panel, without their movements (findings row 330) | `200` the panel; `404` for a partner the person does not see, or none |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Partners lists the capital and each partner's login, share and balance, the largest first; a partner opens in the panel, which lists no movements (UC-040, BR-05, BR-28, findings row 330); a failing database answers 500 | `partners.Capital`, `partners.ListOf` | `TestWeb_R169_UC040_PartnersListsTheCapitalAndEachPartnersShare` |
| New partner, Edit and Delete as the app's: a name 1 to 100 letters, a login another partner holds refused; Delete only at zero capital with nothing waiting (redix-api #100) | `partners.Create`, `partners.Edit`, `partners.Delete` | `TestWeb_R169_UC016_NewPartnerEditAndDeleteAsTheAppsDialogs` |
| The partner history says each line as the app's does, narrowed by partner; a failing database answers 500 (redix-app #101) | `entries.PartnerHistoryOf`, `web.partnerLineValues` | `TestWeb_R169_ThePartnerHistoryTellsEachLineAsTheAppsDoes` |
| A partner's changes need ManageSettings; a finished project changes nothing (AC-04.1); a failing database answers 500 | `web.site.keepPartner` | `TestWeb_R169_APartnersChangesAreGatedAsTheAppsRoutesAre` |

## Left to later use cases

| What | Use case |
| --- | --- |
| Capital movements, and a withdrawn partner's zero balance (FR-25); `IsActive` was removed by findings row 148 | The capital movement use cases (UC-040) | `TestR4_R6_R99_APartnersMoneyIsAnEntryTheOldRoutesAreGoneAndAPartnerMakesNoAccount`, `TestFR25_FR27_BR05_AC25_2_AC27_1_EachBalanceIsItsMovementsAndTheSharesAddUpTo100` |
| Each partner's capital and share, and someone seeing only their own (BR-05, BR-31) | UC-044 "Compute partner shares" |
| A partner's pocket account | Retired by redix-api #99: adding a partner makes no account |
