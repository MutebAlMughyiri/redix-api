[Documentation](../README.md) › UC-008

# UC-008: Add people to a project and tick their permissions

**What it is for:** deciding who works on each project, and what each may do there (FR-36).
**Who uses it:** whoever manages a project's users, for that project alone (BR-33). What each permission allows is UC-009.
**Issue:** redix-api #26, redesigned by redix-api #89 "No roles: each person's permissions ticked per project"; the app side is redix-app #28.

## Endpoints

All need `ManageUsers` in the project, and answer `403` to anyone else.

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `GET /projects/{projectId}/users` | This project's people, those active there first (redix-api #126), by name, with only what they hold in this project and when each was last seen, `lastSeenAt` (redix-api #182) | `200` the users |
| `POST /projects/{projectId}/users` | Adds the person whose email was typed, holding `ReadProject` and the `permissions` ticked: someone already in REDIX as they are, keeping their own name and mobile, or a new account of the email, name and mobile typed (redix-api #190 D7, D11) | `201` the user; `400` `invalidName`, `invalidMobile`, `emailInvalid` or `invalidPermission`; `409` `mobileTaken`, `alreadyInProject` or `adminNotAdded` |
| `POST /projects/{projectId}/users/{userId}/permissions/{permission}` | Ticks one permission | `200` the user; `400` `invalidPermission`; `404` |
| `DELETE /projects/{projectId}/users/{userId}/permissions/{permission}` | Unticks one; `readProject` takes them out of the project | `200` the user; `409` `lastManager`; `404` |
| `PUT /projects/{projectId}/users/{userId}/role-name` with `{ roleName }` | Names what the person is called in this project, free text shown under the project's name on their home; empty clears it, and taking them out of the project clears it too (the owner, 9 Nov 2026) | `200` the user; `400` `invalidRoleName` past 50 characters; `404` someone not in the project |
| `GET /projects` | Open to every session: the projects they hold `ReadProject` in, each with `permissions`, and those they are inactive in with `isInactive` true and no permissions (redix-api #126) | `200` the projects |

A user's answer has `projects: [{ projectId, permissions, roleName, unseenTables, isInactive }]`, one line per project. Making a person inactive in the project and active again is UC-007.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A user sees only their projects (AC-36.1) | `projects.List` | `TestBR33_AC03_1_AC36_1_AC36_2_AProjectIsChangedOnlyByWhoeverManagesItAndListedToWhoeverIsInIt` |
| Adding a person needs a well-formed email, and a refusal creates nothing (AC-55.1, D1, R9) | `users.RefusalOfEmail`, `users.Create`, the unique index on `users.email` | `TestAC02_1_ANewPersonIsKeptAsTypedAndSignsInWithACode`, `TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated` |
| Each project carries what the user holds in it (AC-36.2) | `projects.List` | `TestBR33_AC03_1_AC36_1_AC36_2_AProjectIsChangedOnlyByWhoeverManagesItAndListedToWhoeverIsInIt` |
| A manager sees only their project's people, and none of those people's other projects (BR-33) | `users.Routes.list` | `TestBR33_OnlyWhoeverManagesAProjectsUsersSeesAndChangesItsPeopleAndNoOtherProjects` |
| Who is added holds what was ticked and `ReadProject`, never the admin's permission | `users.Create` | `TestFR02_AManagerAddsSomeoneWithReadProjectTheTicksAPartnerUntickedAndARoleName`, `TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated` |
| Someone already in REDIX is added by their email, in any case of its letters, with their own name and mobile; someone already in the project, and the admin, are refused (redix-api #190 D11, G1) | `users.Create` | `TestR190_D11_SomeoneAlreadyInREDIXIsAddedByTheirEmail`, `TestUC008_BR33_SomeoneAlreadyInREDIXIsAddedByTheirEmailSeeingTheProjectAndNothingMore` |
| A person with no name typed goes by their email until they type one in Settings (redix-api #190 D12) | `users.NameOf` | `TestR190_D12_R17_APersonWithNoNameGoesByTheirEmailUntilTheyTypeOne` |
| A tick gives one permission, once; unticking takes it | The unique index, `users.Routes.give`, `users.Routes.take` | `TestUC008_AC21_1_ATickGivesOnePermissionOnceAndAnUntickTakesItEachInTheHistory` |
| Unticking `ReadProject` takes them out of the project | `users.Routes.take` | `TestUC126_TakingReadProjectTakesSomeoneOutWithTheirRoleNameAndBeingInactive` |
| A tick, an untick or a role name sent twice at the same moment answers as done for both, keeping one row or none (findings row 190): a change is made in one transaction, after the one before it | `db.InTx`, `users.Give`, `users.Take`, `users.NameRole` | `TestRow190_ATickAnUntickOrARoleNameSentAtTheSameMomentAnswersAsDoneForAll` |
| The admin's permission, or an unknown name, is refused | `access.Permission.UnmarshalJSON` | `TestUC008_AC21_1_ATickGivesOnePermissionOnceAndAnUntickTakesItEachInTheHistory` |
| A project keeps at least one active person managing its users (BR-29); someone inactive there does not count (redix-api #126) | `users.isTheLastManager` | `TestBR29_TheLastActiveManagerKeepsManagingUsers` |
| The people of a project are listed those active there first, by name | `users.Routes.list` | `TestD7_R126_MembersComeInArabicDictionaryOrderTheInactiveLeftOutAndListedLastAmongThePeople` |
| Each person says when they were last seen, on any device - their latest sign-in or renewal -, or `1900-01-01T00:00:00Z` before their first; the app's Users rows and the web's say «آخر دخول …» or «لم يدخل بعد» (redix-api #182) | `users.lastSeenOf` | `TestIssue182_EachPersonSaysWhenTheyWereLastSeenOrNeverBeforeTheirFirstSignIn`, `TestWeb_R182_UsersSaysWhenEachPersonLastSignedInOrThatTheyHaveNotYet` |
| Every permission ticked or unticked is in the History table | `history.Write` | `TestUC008_AC21_1_ATickGivesOnePermissionOnceAndAnUntickTakesItEachInTheHistory` |

## On the web: Users (redix-api #173)

The web's Users is the app's screen in the shell, its item in the side menu for whoever manages the project's users: everyone in the project, the inactive last, by name, from `users.ListOf`, the function `GET /projects/{id}/users` calls too, each with their email, role name and mobile, how many permissions they hold here, and said disabled when they are; the search finds a name, email, mobile or role name, as the app's does. A row opens the person in the details panel. Edit asks what the app's dialog asks and sends it as the app does - the name, mobile and email through `users.EditDetails` only when one changed, then the role name through `users.NameRole` only when it changed; Disable, asked first, and Enable go through `users.Disable` and `users.Enable`. These are the rules `PUT /users/{userId}`, `…/role-name` and `…/disable|enable` call too, run through the shared changes.Writer; as the app's routes, a finished project's users stay manageable. New user, from Users' button, asks what the app's screen asks and adds the person through `users.Create`, the rule `POST /projects/{id}/users` runs: the email, name, role name and mobile; the permissions to tick in the app's order, Read project always; and the tables to tick from `entries.SightTablesOf`, the function `GET /projects/{id}/tables` answers, each item's tick over its tables', every one seen until unticked. Kept, the form starts again and the person shows in the details panel, as Add entry does; refused, the form keeps what was typed and says why. A person's Permissions, from their panel, shows what they hold here as the app's screen does, with the same ticks New user draws (one owner, `permissionTickList` and `tableTicks`), and keeps each tick at once, as the app does: a permission through `users.Give` or `users.Take` (taking Read project takes them out of the project, and the page empties as the app's does), an item's tables or one table through `users.SeeTables`, all an item's in one change; the page is drawn again as they then hold it, an item's tick between while only some of its tables are, and their panel beside it. My permissions, Ask for permissions and Permission requests are on UC-009's web section. Its pages are in `go-backend/web` (`users.go`, `users.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/users?text=` | Users, searched | `200` the tab's content; the item stays out of the menu without ManageUsers |
| `GET /details/user/{id}` | A person in the details panel; `?asking=edit` or `disable` | `200` the panel or its form; `404` without ManageUsers, or for someone not in the project |
| `GET /tab/newUser` | New user | `200` the form; the tab stays out of reach without ManageUsers |
| `POST /users/new` | Adds the person New user typed (`email`, `name`, `roleName`, `mobile`, each `permission` and `seen` table ticked) | `200` the form again with the person in the details panel, or the form saying why not; `403` without ManageUsers |
| `GET /tab/userPermissions?user={id}` | A person's Permissions | `200` the page; its title only for someone not in the project |
| `POST /user/{id}/permission/{permission}`, `POST /user/{id}/tables?table=` | Keeps one tick at once: given or seen while `held` is sent, taken otherwise | `200` the page again with the person beside it, or saying why not; `403` without ManageUsers; `404` for someone or something not in the project |
| `POST /user/{id}/edit`, `…/disable`, `…/enable` | Keeps Edit (`name`, `mobile`, `email`, `roleName`), or disables or enables the person | `200` the panel showing them, Users beside it; or the form or the panel saying why not; `403` without ManageUsers; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Users lists everyone in the project, the inactive last, with their role name and permission count; the search finds name, email, mobile or role name | `users.ListOf`, `web.searchHolds` | `TestWeb_R173_UC008_UsersListsEveryoneAsTheAppsScreen` |
| Edit, Disable and Enable as the app's: a mobile and an email the rules accept, a role name of at most 50 letters, never the last manager of the users disabled (UC-007) | `users.EditDetails`, `users.NameRole`, `users.Disable`, `users.Enable` | `TestWeb_R173_UC007_EditDisableAndEnableAsTheAppsDialogs` |
| New user asks what the app's screen asks: the permissions in the app's order, Read project ticked and fixed, never Approve projects, the reports group, the tables ticked | `web.permissionTicks`, `entries.SightTablesOf` | `TestWeb_R173_UC008_NewUserAsksWhatTheAppsScreenAsks` |
| New user adds the person with Read project and what is ticked, the tables unticked unseen; a person already in the project refused (FR-02) | `users.Create` | `TestWeb_R173_UC008_NewUserAddsThePersonWithWhatIsTicked` |
| New user is for whoever manages the project's users; a failing database answers 500 | `web.site.createUser`, `web.menuNeeds` | `TestWeb_R173_NewUserIsForWhoeverManagesTheUsers` |
| A person's Permissions shows what they hold here: the permissions, the tables they see | `users.ListOf`, `entries.SightTablesOf`, `web.permissionTickList`, `web.tableTicks` | `TestWeb_R173_UC008_PermissionsShowWhatThePersonHoldsAsTheAppsScreen` |
| Each tick is kept at once as the app's: an item's tables in one change and its tick between while some are seen, the last manager of the users kept, Approve projects never given, Read project taken taking them out | `users.Give`, `users.Take`, `users.SeeTables` | `TestWeb_R173_UC008_EachTickIsKeptAtOnceAsTheAppsScreenKeepsIt` |
| Permissions is for whoever manages the project's users; a failing database answers 500 | `web.site.keepTick`, `web.menuNeeds` | `TestWeb_R173_PermissionsAreForWhoeverManagesTheUsers` |
| Users is for whoever manages the project's users; a failing database answers 500 | `web.site.keepUser`, `web.menuNeeds` | `TestWeb_R173_UsersAreForWhoeverManagesThem` |

## Left to later use cases

Opening the project list right after sign-in, and the default project (UC-010).
