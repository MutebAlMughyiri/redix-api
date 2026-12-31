[Documentation](../README.md) › UC-066

# UC-066: Register a project, and approve it

**What it is for:** letting a new project in, with its own project manager, once an admin has approved it (FR-52, BR-29, BR-34).
**Who uses it:** anyone signed in, a newcomer signing in with a code first (UC-002, redix-api #190 R15). Only the admin approves, and that is all the admin does.
**Issue:** redix-api #83; the app side is redix-app #79. Registering with no session, and the login it made, went with redix-api #190 (R15).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /projects` | Any session | `201` the project, with the caller as manager; `400` `invalidName`, `unitNameTaken` or `invalidDescription` |
| `GET /projects/registered?take=&before=` | `ApproveProjects` | `200` what is waiting, by start date, with the manager's name, email and mobile. A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `POST /projects/{projectId}/approve` | `ApproveProjects` | `200`, and the general cash supplier is added (UC-017); `404`; `409` `notPending` |
| `POST /projects/{projectId}/reject` with `{ reason }` | `ApproveProjects` | `200`; `400` `reasonRequired` for no reason, `invalidReason` for one over 500 characters (#107 R4); `404`; `409` `notPending` |

`POST /projects` takes no partners since 3 December 2026 (redix-api #193 R35): whose money a project holds is the tables of its «رأس المال», a sheet added as any other.

A project answers `status`, now also `pendingApproval` or `rejected`, and `rejectionReason`.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Someone signed in, a newcomer too, registers a project and manages it, all or nothing; with no session nobody does (redix-api #190 R15) | `projects.Create` | `RegisterAProjectAndApproveItTest.aNewcomerSignsInRegistersAProjectAndManagesIt`, `RegisterAProjectAndApproveItTest.theAdminSeesWhatIsNeededToDecide`, `ManageProjectsAndUnitsTest.whoeverStartsAProjectManagesIt`, `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission`, `ManageProjectsAndUnitsTest.aBadUnitNameCreatesNothing`, `ManageProjectsAndUnitsTest.aRequestMissingAFieldIsABadRequest`, `ManageProjectsAndUnitsTest.aNewProjectCannotRepeatAUnitsNameAndSavesNothing`, `RegisterAProjectAndApproveItTest.aBadFieldCreatesNothing` |
| A waiting project gives no permission (BR-34, AC-52.1) | `access.Book.Of` | `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission` |
| Only the admin approves, and sees what is needed to decide (AC-52.1) | `access.ApproveProjects` | `RegisterAProjectAndApproveItTest.aNewcomerSignsInRegistersAProjectAndManagesIt`, `RegisterAProjectAndApproveItTest.theAdminSeesWhatIsNeededToDecide` |
| The admin sees nothing inside a project (BR-29) | `project_permissions` rows | `PermissionsTest.everyRouteRefusesWhoeverLacksItsPermissionAndOpensOnceItIsTicked`, `PermissionsTest.everyRouteApprovingProjectsRefusesWhoeverLacksItAndOpensForTheAdmin` |
| A project is ready as it is made, with no item (redix-api #193 R34); approving adds the four fixed columns and the movement type (#196 R7, #211 D7), the general cash supplier, tells the manager and opens the permissions; a project is decided once (BR-34) | `projects.Create`, `projects.ApproveProject` | `ManageSuppliersTest.anApprovedProjectStartsWithTheGeneralCashSupplier`, `PermissionsTest.whoeverRegistersAProjectHoldsEveryPermissionOfAProjectInItButRemovingAndRestoringApprovedEntries`, `RegisterAProjectAndApproveItTest.everyDecisionIsInTheHistory` |
| A project registered tells every admin it waits for their approval, and nobody else; tapping it opens Registered projects, on the app and the web (the owner, 28 Dec 2026) | `projects.addWithManager`, `notifications.TellServerHolders`, `Kind.IsForOutsiders` | `RegisterAProjectAndApproveItTest.aProjectRegisteredTellsTheAdminItWaits`, `RegisterAProjectAndApproveItTest.nobodyButTheAdminIsToldOfAProjectRegistered`, `redixweb.NotificationsTest.aProjectRegisteredShowsInTheAdminsNotificationsAndOpeningItBringsRegisteredProjectsInFront` |
| A project decided is read in the bell of every admin it waited for (UC-036, the owner, 28 Dec 2026) | `projects.decideProject`, `notifications.Settle` | `TellPeopleWhatHappenedTest.aProjectDecidedIsReadForTheAdminItWaitedFor` |
| A rejection says why, once, and each decision is in the History table (AC-52.2) | `projects.RejectProject`, `history.Write` | `RegisterAProjectAndApproveItTest.aRejectionSaysWhy`, `RegisterAProjectAndApproveItTest.aProjectIsDecidedOnce` |
| A project manager cannot take over the admin | `users.mayChange`, `users.Create` | `ManageUsersTest.someoneWithNoRoleOverALoginCannotChangeIt`, `ManageUsersTest.aManagerCannotChangeSomeoneInAnotherProject`, `ManageUsersTest.aManagerCannotTakeOverTheAdmin`, `AddPeopleToAProjectAndTickTheirPermissionsTest.someoneAlreadyInRedixIsAddedByTheirEmailWithTheirOwnNameAndMobile` |

## On the web (redix-api #164, #190 R15)

The project menu's «تسجيل مشروع جديد», and a newcomer's empty list, open the form in a tab of its own: the project, its units added one at a time (UC-006); the person registering is its manager. Sending calls `projects.Create`, the rule `POST /projects` calls. Its pages are in `go-backend/web` (`register.go`, `register.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/registerProject` | The form, in its tab | `200` the tab's content |
| `POST /register/{list}` | Adds the unit typed (`unitName`), or removes the one at `remove`, among those sent (`unit`) | `200` the list alone; `404` for a list the form has not |
| `POST /register` | Sends the project for approval | `200` the form emptied, saying the project waits for the admin, the project menu beside it holding it; or as typed with the refusal's words |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Registering is a signed-in person's alone (redix-api #190 R15) | `web/shell.Site.Working` | `redixweb.RegisterAProjectTest.signedInTheProjectMenuRegistersAProjectThePersonManages`, `redixweb.RegisterAProjectTest.registerNewProjectOpensItsFormInATabOfItsOwnAndCancelClosesIt` |
| A refusal answers the app's words and keeps what was typed | `web/registration.site.register` | `redixweb.RegisterAProjectTest.twoUnitsOfOneNameAreRefusedWithTheApisWordsAndWhatWasTypedStays` |
| Add and Remove answer the list alone; a blank is not added | `web/registration.site.registerUnits` | `redixweb.RegisterAProjectTest.unitsAreAddedOneAtATimeByEnterOrAddAndRemoved` |
| A person registers a project they manage, holding no item; a name it may not have is refused in the app's words (UC-006, redix-api #193 R12) | `projects.Create` | `redixweb.RegisterAProjectTest.signedInTheProjectMenuRegistersAProjectThePersonManages`, `redixweb.RegisterAProjectTest.aRegistrationWaitsForTheAdminAndItsManagerFollowsItInTheirList` |
