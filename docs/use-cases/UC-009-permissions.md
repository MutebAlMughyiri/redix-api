[Documentation](../README.md) › UC-009

# UC-009: Permissions

**What it is for:** making the server the real guard of who may do what (FR-03, FR-36, NFR-08), keeping every project separate (BR-33), with what each person holds kept in the database (BR-32).

**Who uses it:** every request passes through it. Whoever manages a project's users ticks each person's permissions in the app (UC-008).
**Issue:** redix-api #27, redesigned by redix-api #89 "No roles: each person's permissions ticked per project"; the app side is redix-app #75.

## How it works

There are no roles. A route names a permission, and a database row says who holds it: across the system in `system_permissions`, in one project in `project_permissions`, once that project is approved (UC-066). Both are read on each request, so a change counts at the next request, with no new sign-in and no release.

| Table | Holds |
| --- | --- |
| `system_permissions` | What a user holds everywhere: the admin's `ApproveProjects`, made with the admin at the first start |
| `project_permissions` | What a user holds in one project, one row per permission ticked |

Holding `ReadProject` is being in the project. Whoever registers a project holds every permission of a project in it. `ApproveProjects` is never held in a project: the API refuses it and the database's check refuses it too.

## The permissions

| Permission | Where | What it allows |
| --- | --- | --- |
| `ApproveProjects` | The system | Seeing the registered projects, and approving or rejecting them |
| `ReadProject` | A project | Opening the project and reading everything in it |
| `ManageUsers` | A project | Adding people to the project and ticking their permissions |
| `SeeAllCapital`, `SeeChosenCapital` | - | **Retired 24 Nov 2026 (redix-api #184 D1):** a table is ticked for each person; the names keep their places, so a History line that gave or took one still reads, and no route takes them |
| `ManageProject` | A project | Its name, units and documents, and closing it |
| `ManageStructure` | A project | Categories, items, tables and columns |
| `ManageSettings` | A project | Payment methods, accounts, suppliers and contracts |
| `AddSupplier` | A project | Adding a supplier while entering; without `ManageSettings` it waits for approval |
| `ChargeAnyAccount` | A project | Paying from any account; without it, only from those in one's custody |
| `RecordEntries` | A project | Entering purchases and contractor payments |
| `ManageAnyEntry` | A project | Changing, sending and deleting an entry someone else entered, or one waiting |
| `DeleteEntries` | A project | Deleting an entry not yet approved (UC-033) |
| `AttachFiles` | A project | Keeping a picture or a file for an entry, a receipt or a contract |
| `ApproveEntries` | A project | Approving or rejecting what waits, and reversing an approved entry |
| `MoveMoney` | A project | Revenue and reconciling |
| `SeeReports` | A project | «يرى التقارير»: opening the reports, the periodic report, an item's report, a contract's and the VAT statement (redix-api #131) |
| `GenerateReports` | A project | «يُصدر التقارير»: issuing the periodic report and taking every report's Excel and PDF (redix-api #131, BR-31) |
| `SeeProjectHistory` | A project | «يرى سجل المشروع»: reading «سجل المشروع», every action in the project, each line only for whoever may see its record (UC-069) |
| `ManageProjectFiles` | A project | «ملفات المشروع»: taking the project's archive, which holds everything, every table and the history included; retrieving one over the project; loading a project file from Excel (UC-073, UC-071) |

A new permission is code: a route has to name it, and a migration adds it. The database refuses a permission the code does not know.

## Routes

| Route | Needs | Answers |
| --- | --- | --- |
| `GET /projects` | Any session | The projects they hold `ReadProject` in, and those they registered that wait, each with `permissions`; those they are inactive in with `isInactive` true and no permissions (redix-api #126) |
| `GET /projects/{projectId}/users` | `ManageUsers` | `200` this project's people, each with what they hold in it |
| `POST /projects/{projectId}/users` | `ManageUsers` | `201` a new login holding `ReadProject`, the `permissions` ticked, and every table but the `unseenTableIds`; `400` `invalidPermission` or `unknownTable`, and `badRequest` for a retired capital permission |
| `POST /projects/{projectId}/users/{userId}/permissions/{permission}` | `ManageUsers` | `200`; `400` `invalidPermission`, a retired capital permission too; `404` someone not in the project |
| `DELETE /projects/{projectId}/users/{userId}/permissions/{permission}` | `ManageUsers` | `200`; `ReadProject` takes every one of theirs; `409` `lastManager` |
| `POST /projects/{projectId}/users/{userId}/partners/{partnerId}`, and `DELETE` | - | **Retired 24 Nov 2026 (#184):** it is ticked as any table, through `POST /projects/{projectId}/users/{userId}/tables` |
| `PUT /projects/{projectId}/users/{userId}/role-name` | `ManageUsers` | `200` names `{ roleName }`, a label only that decides nothing; `400` `invalidRoleName` |
| `POST /projects/{projectId}/users/{userId}/disable` and `/enable` | `ManageUsers` | `200` makes the person inactive in this project or active again (redix-api #126, UC-007); `409` `lastManager` on disable; `404` someone not in the project |
| `PUT /users/{userId}` | See below | `200`; `403` `otherProject` |

A permission is named in the route as the app names it, `approveEntries`, whatever its case.

A login is shared across projects, so changing one needs `ManageUsers` in every project that login is in, and a login holding a system permission can never be changed there. Otherwise, one project's manager could type another email, whose code signs in to another project, or as the admin.

A session answers `permissions`, what the user holds everywhere.

## Moving from roles

.NET's migration `PermissionsPerPerson`, before the data moved to SQLite, gave each person every permission their roles held in each project, and `DeleteEntries` to whoever held `RecordEntries`; the admin's role became his permission. Then it dropped `Roles`, `RolePermissions`, `UserRoles` and `ProjectMembers`. Going back cannot rebuild the roles from ticked permissions: only a backup taken before it does.

.NET's migration `ReportPermissions` (redix-api #131 D3) gave `SeeReports` to everyone holding `ReadProject`, and `GenerateReports` to everyone holding `MoveMoney` or `SeeAllCapital`, so nobody lost a report or a file they had; the two are ticked like any other since, and someone added later holds them only once ticked. Going back takes both away.

## Rules and where they are proven

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The admin holds approving projects from the first start | `auth.SeedAdmin` | `SignInWithACodeSentToTheEmailTest.theFirstUserIsTheAdminFromConfigurationWhoApprovesProjects` |
| A change in the database counts at the next request (BR-32) | `access.Book.Of` | `PermissionsTest.aNewRowGivesAPermissionAtTheNextRequest` |
| A project someone is inactive in gives him nothing, so every route of it refuses him (redix-api #126) | `access.Book.Of` | `ManageUsersTest.everyRouteOfAProjectHeIsInactiveInRefusesHimAsForAProjectHeIsNotIn`, `ManageUsersTest.inactiveInOneProjectHeWorksInAnotherWithTheSameSession` |
| A permission held everywhere reaches every project, and a project that is not there is not found (BR-29) | `access.Access.In` | `PermissionsTest.aPermissionHeldEverywhereReachesEveryProjectAndAnUnknownOneIsNotFound`, `PermissionsTest.theAdminHoldsApprovingProjectsFromTheFirstStart` |
| The database refuses an unknown permission, and the admin's in a project (BR-32) | The `CHECK` on `project_permissions.permission`, migration 00009 | - |
| #184 D1-D3 (the owner, 24 Nov 2026, redix-api #184): whoever manages the users sees every table, whatever is ticked, standing gray on their Permissions with why; a person's capital sight before became ticks of the tables, nobody gaining or losing any. A partner's own table, always theirs, went with partners' logins (redix-api #193 R35) | `access.Access.Sees`, the view `unseen_tables`, migrations 00029 and 00042 | `ChooseTheTablesAPersonSeesTest.theTablesListHoldsEveryTableForAManagerAndTheSeenOnesForAnyoneElse`, `ChooseTheTablesAPersonSeesTest.aTableIsOfferedUntilUntickedAndATickBringsItBack` |
| Every route of a project names a permission, as the API document says | the gates `access.Gate.Needs` and `Changes` | `PermissionsTest.everyRouteOfAProjectNamesAPermission`, `PermissionsTest.everyChangingRouteNamesAPolicy` |
| Every route refuses whoever lacks its permission and opens once it is held, swept from the API document, a project's routes in the project and the rest everywhere | the gates | `PermissionsTest.everyRouteRefusesWhoeverLacksItsPermissionAndOpensOnceItIsTicked`, `PermissionsTest.everyRouteApprovingProjectsRefusesWhoeverLacksItAndOpensForTheAdmin` |
| A permission is read by its name, in any case, and nothing else: an unknown name or a number is none | `access.Permission.UnmarshalJSON` | `PermissionsTest.theDatabaseRefusesAPermissionTheCodeDoesNotKnowAndTheAdminsInAProject` |
| Every control the web offers by a permission - each side-menu item and tab of `menuNeeds`, and each button a page grays or leaves out - is usable with it and not without, as the app's own sweep (redix-app findings row 134) | `web.page.offers`, `web.page.may` | - |
| Every permission gates a control of the web, but reading the project, charging any account and the two capital ticks | the same | - |
| Add entry opens only for whoever may record entries, as the app's button | `web.menuNeeds` | - |
| Another project answers 403 (AC-36.1) | `PermissionHandler` | `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| What a user may do follows what is ticked in each project (AC-36.2) | `access.Access.In` | `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| Field and Reader cannot change a project (AC-03.1) | `PermissionHandler` | `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| No session answers 401 (AC-N08) | `PermissionHandler` | `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| Whoever registers a project holds all 17 in it (BR-29) | `projects.addWithManager` | `ManageProjectsAndUnitsTest.whoeverStartsAProjectManagesIt`, `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission` |
| Deleting is its own permission | `entries.Routes.delete` | `EditOrDeleteAnUnapprovedEntryTest.aBillNotApprovedIsDeletedDraftWaitingOrRejectedAndItsHistoryStays`, `EditOrDeleteAnUnapprovedEntryTest.deletingIsAPermissionOfItsOwn` |
| redix-api #131 D3: the upgrade gives `SeeReports` to everyone in a project, and `GenerateReports` to whoever moved money or saw all capital | .NET's migration `ReportPermissions` | None: .NET's migration of .NET's own data, which Go's `00001_schema.sql` starts from (redix-api #178 D6) |
| BR-33, NFR-12: a permission counts only in the project it was ticked in, so any number of projects run side by side on one design | `access.Book.Of` | `access_test.PermissionsTest.anotherProjectIsForbidden, PermissionsTest.permissionsFollowWhatIsTickedInEachProject |

## Asking for a change (redix-api #112)

From صلاحياتي a person asks for permissions given and taken away in the project, with a reason; nothing changes until whoever holds `ManageUsers` there approves it, through the same path ticking takes, so the last manager keeps managing (BR-29). One request waits per person per project: a new one replaces it. The managers are told of a new request under the bell, the person of the answer; a rejection carries its reason. Every request, replacement, withdrawal and decision is a History line on `PermissionRequests`.

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/permission-requests/mine` | `ReadProject` | `200` the person's latest request, waiting or decided, as a list of one; empty when they never asked |
| `POST /projects/{projectId}/permission-requests` `{ gives, takes, reason }` | `ReadProject` | `201` the request, replacing the waiting one; `400` `nothingAsked`, `invalidPermission` (unknown, `ApproveProjects`, or `ReadProject`), `alreadyHeld`, `notHeld`, `reasonRequired`, `invalidReason` (past 500 letters) |
| `DELETE /projects/{projectId}/permission-requests/mine` | `ReadProject` | `200`, the waiting request withdrawn; `404` for none |
| `GET /projects/{projectId}/permission-requests` | `ManageUsers` | `200` every waiting request, oldest first, each with `displayName` |
| `POST /projects/{projectId}/permission-requests/{requestId}/approve` | `ManageUsers` | `200`: what still changes something is applied as ticking does; `409` `lastManager`; `404` for no waiting request in the project |
| `POST /projects/{projectId}/permission-requests/{requestId}/reject` `{ reason }` | `ManageUsers` | `200`; `400` `reasonRequired`, `invalidReason`; `404` |

| Rule | Proven by |
| --- | --- |
| #112 R1, R2, R5, R6: asking changes nothing, the managers are told, and the request waits on their list with the person's name | `users.AskForAPermissionChangeTest.askingChangesNothingUntilAManagerDecidesAndTheManagersAreTold |
| #112 R4, R6, R11: an approved request is applied as ticking is, what changes nothing is left, and the person is told | `users.AskForAPermissionChangeTest.anApprovedRequestIsAppliedAsTickingIsAndThePersonIsTold |
| #112 R8: a rejection needs its reason, changes nothing, and the person reads it | `users.AskForAPermissionChangeTest.aRejectionNeedsItsReasonAndChangesNothing |
| #112 R7: a new request replaces the waiting one, and one is withdrawn | `users.AskForAPermissionChangeTest.aNewRequestReplacesTheWaitingOneAndOneCanBeWithdrawn |
| #112 R10: a request asks only for what changes something, with a reason | `users.AskForAPermissionChangeTest.aRequestAsksOnlyForWhatChangesSomethingWithAReason |
| #112 R4, BR-29: the last manager keeps managing users whatever they ask | `users.AskForAPermissionChangeTest.theLastManagerKeepsManagingUsersWhateverTheyAsk |
| Findings row 289 (the owner, 1 Dec 2026): a finished project takes requests as it takes its users, asking, withdrawing, approving and rejecting among them, so who reads it may still change | `users.AskForAPermissionChangeTest.aFinishedProjectTakesRequestsAsItTakesItsUsers |

## Which tables one sees (redix-api #106)

A manager unticks, for one person in one project, the tables they may not see: an item's tables, contracts among them, those of «رأس المال» as any other (redix-api #193 R33). Everyone sees every table until unticked, a table added later included (D1, R5, R8). An entry's table is its row of `entry_tables`. One owner answers whether a person sees a table, `access.Access.Sees`, and every reader of entries asks it.

| What | For someone unticked from a table |
| --- | --- |
| «القيود», the entry's page, search, waiting for approval, the approval history, «سجل المشروع» | Its entries are not there; one opened, approved, edited or removed by id answers `404` (R9) |
| Add entry's tables, an item's tables | It is not offered; recording into it answers `400` `unknownTable` (R10) |
| The summary, an account's balance, what waits, an item's or a contract's report and their files | Only the entries of the tables one sees count, so the figures add up (R6, D6) |
| The periodic report, its files, the contracts' statement and the VAT statement | One document for everyone: `403` for anyone unticked from any table (R7, R12) |
| An entry sent for approval | Nobody is told of an entry whose table they do not see (R11) |
| An entry's invoice, a contract's document | Downloaded by id, it answers `404` (R9, findings row 496) |

| Route | Needs | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/tables` | `ReadProject` | `200` the tables as «الجداول» ticks them, by category and item in the order of the report, finished contracts included: those the caller sees, and to whoever holds `ManageUsers` every one, so a manager unticked from one can tick it back (G2) |
| `POST /projects/{projectId}/users/{userId}/tables` `{ seen, tableIds }` | `ManageUsers` | `200` ticks the tables for the person again when `seen`, or unticks them, all of an item's in one request (findings row 280); `404` for a table neither a group nor a contract of the project, or someone not in it, and nothing changes |

`POST /projects/{projectId}/users` takes `unseenTableIds`, the tables the new person starts unticked from, `400` `unknownTable` for one not the project's; the users list and `GET /projects` give each person's `unseenTables`. Every tick is a line of «سجل المشروع», «رؤية الجدول» taken or given (R13). An archive carries the ticks, and a retrieve puts them back with the tables they name (UC-073).

| Rule | Proven by |
| --- | --- |
| #106 R5, R6, R9: an unticked table's entries are neither listed nor found, and nothing changes before anything is unticked | `entries.ChooseTheTablesAPersonSeesTest.anUntickedTablesEntriesAreNeitherListedNorFound` |
| #106 R6, D6: the summary, the balances and the item report count only the tables one sees | `entries.ChooseTheTablesAPersonSeesTest.theSummaryTheBalancesAndTheItemReportCountOnlyTheTablesOneSees` |
| #106 R7, R12: the periodic report, its files, the contracts' and the VAT statement are for whoever sees every table | `entries.ChooseTheTablesAPersonSeesTest.theWholeDocumentsAreForWhoeverSeesEveryTable` |
| #106 R6, R8, R10, D1: a table is offered until unticked, recording into it is then refused, and ticking it brings it back | `entries.ChooseTheTablesAPersonSeesTest.aTableIsOfferedUntilUntickedAndATickBringsItBack` |
| #106 R11: only those who see an entry's table are told of it | `entries.ChooseTheTablesAPersonSeesTest.onlyThoseWhoSeeAnEntrysTableAreToldOfIt` |
| #106 R9, findings row 496: an unticked table's files, an entry's invoice or a contract's document, are not found | `entries.ChooseTheTablesAPersonSeesTest.anUntickedTablesFilesAreNotFound` |
| #106 R3, R13: a new person starts unticked from what the form left unticked, and every tick is a History line | `entries.ChooseTheTablesAPersonSeesTest.aNewPersonStartsUntickedFromWhatTheFormLeftUnticked` |
| #106 R4, D9, G2: the tables list holds every table for a manager and the seen ones for anyone else | `entries.ChooseTheTablesAPersonSeesTest.theTablesListHoldsEveryTableForAManagerAndTheSeenOnesForAnyoneElse` |
| #106: every route the sight reaches answers a failing database | `entries. |

## On the web: My permissions and Permission requests (redix-api #173)

The web's My permissions is the app's screen in the shell, its item in the side menu for everyone in the project: the hint; the latest request, from `users.MyRequestOf`, the function `GET …/permission-requests/mine` answers, saying where it stands, a rejection's reason in it, and while it waits what it asks, why and when, with Withdraw, through `users.Withdraw`; the permissions held, read only, drawn by the same owner as New user's and a person's Permissions, the search keeping those whose name or hint holds it, as the app's does; and the tables they see, saying when some are not theirs. Ask for permissions, a finished project's too (findings row 289), ticks every project permission as held, Read project fixed and one of the capital pair at most, and keeps Send gray until a tick changes; Send asks the reason in the details panel, what the ticks give and take named below it, and keeps the request through `users.Ask`; sent, My permissions comes to the front saying so and Ask closes, as the app's screen pops. Permission requests, for whoever manages the project's users, lists every request waiting from `users.WaitingRequestsOf`, who asked and what, why and when, with Approve, through `users.Approve`, and Reject, asking the reason in the details panel, through `users.Reject`; each decision is said by name. These are the rules the app's routes call, run through the shared changes.Writer, which a finished project takes as the API's routes do. Its pages are in `go-backend/web` (`requests.go`, `requests.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/myPermissions?text=` | My permissions, searched | `200` the tab's content |
| `POST /permission-request/withdraw` | Withdraw | `200` My permissions saying it was withdrawn, or why not |
| `GET /tab/permissionRequest` | Ask for permissions | `200` the form |
| `GET /details/permission-request?permission=` | Send's dialog: the reason, what the ticks ask | `200` the panel |
| `POST /permission-request` | Sends the request: each `permission` ticked and the `reason` | `200` My permissions in front saying it was sent (`HX-Retarget` the content area); or the dialog saying why not |
| `GET /tab/requests` | Permission requests | `200` the tab's content; the item stays out of the menu without ManageUsers |
| `GET /details/permission-request/{id}/reject` | Reject's sheet | `200` the panel; `404` without ManageUsers, or for no request waiting with that id |
| `POST /permission-request/{id}/approve`, `…/reject` | Approves, or rejects with `reason` | `200` Permission requests saying so, or why not; a rejection refused keeps its sheet; `403` without ManageUsers; `404` for an action there is none of, or no request waiting |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| My permissions shows what the caller holds, read only, searched by name and hint, and says when some tables are not theirs | `web.myPermissionsShown`, `web.permissionTickList`, `web.tableTicks` | `redixweb.PermissionRequestsTest.askForPermissionsSendsARequestMyPermissionsSaysItWaitsAndWithdrawTakesItBack`, `redixweb.PermissionRequestsTest.aRequestStartsFromWhatThePersonHoldsSoItAsksOnlyForWhatTheyLack` |
| Ask for permissions asks what changes, with a reason; sent, My permissions says so and shows it waiting; Withdraw takes it back; a finished project takes it too (R1, R8, R10, findings row 289) | `users.Ask`, `users.Withdraw`, `web.site.askingChange` | `redixweb.PermissionRequestsTest.askForPermissionsSendsARequestMyPermissionsSaysItWaitsAndWithdrawTakesItBack` |
| Permission requests lists each waiting request; Reject asks a reason; Approve gives what was asked; each decision said by name (R3, R4, R8) | `users.WaitingRequestsOf`, `users.Approve`, `users.Reject` | `redixweb.PermissionRequestsTest.aRequestRejectedWithItsReasonIsSaidRejectedOneApprovedChangesThePermissions` |
| Permission requests is for whoever manages the project's users; a finished project's are decided too (findings row 289); a failing database answers 500 | `web.site.decideRequest`, `web.menuNeeds` | - |

## Left to later use cases

The OWASP MASVS review in AC-N08 comes before release.
