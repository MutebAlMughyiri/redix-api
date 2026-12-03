[Documentation](../README.md) › UC-066

# UC-066: Register a project, and approve it

**What it is for:** letting a new project in, with its own project manager, once an admin has approved it (FR-52, BR-29, BR-34).
**Who uses it:** anyone signed in, a newcomer signing in with a code first (UC-002, redix-api #190 R15). Only the admin approves, and that is all the admin does.
**Issue:** redix-api #83; the app side is redix-app #79. Registering with no session, and the login it made, went with redix-api #190 (R15).

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /projects` | Any session | `201` the project, with the caller as manager; `400` `invalidName`, `unitNameTaken` or `invalidDescription` |
| `GET /projects/registered` | `ApproveProjects` | `200` what is waiting, by start date, with the manager's name, email and mobile |
| `POST /projects/{projectId}/approve` | `ApproveProjects` | `200`, and the general cash supplier is added (UC-017); `404`; `409` `notPending` |
| `POST /projects/{projectId}/reject` with `{ reason }` | `ApproveProjects` | `200`; `400` `reasonRequired` for no reason, `invalidReason` for one over 500 characters (#107 R4); `404`; `409` `notPending` |

`POST /projects` takes `partners`, the names of its partners in order, left out for none: each becomes a table of its رأس المال, which the project holds from its registration, once it is approved (redix-api #109, #193 R12). A blank or overlong name answers `invalidName`, and nothing is kept.

A project answers `status`, now also `pendingApproval` or `rejected`, and `rejectionReason`.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Someone signed in, a newcomer too, registers a project and manages it, all or nothing; with no session nobody does (redix-api #190 R15) | `projects.Create` | `TestUC066_R190_R15_ANewcomerSignsInRegistersAProjectAndTheAdminSeesItWaiting`, `TestUC004_StartingAProjectMakesItsStarterItsManagerWaitingForTheAdmin`, `TestUC004_AProjectIsRefusedForEachReason` |
| Its declared partners are kept in their order with it, each with its History line | `projects.declaredPartners` | `TestUC066_D294_ARegisteredProjectsPartnersEachHaveTheirCreateLine` |
| A waiting project gives no permission (BR-34, AC-52.1) | `access.Book.Of` | `TestBR34_NoPermissionCountsInAProjectNotYetApproved` |
| Only the admin approves, and sees what is needed to decide (AC-52.1) | `access.ApproveProjects` | `TestUC066_R190_R15_ANewcomerSignsInRegistersAProjectAndTheAdminSeesItWaiting` |
| The admin sees nothing inside a project (BR-29) | `project_permissions` rows | `TestFR03_EveryRouteRefusesWhoeverLacksItsPermissionAndOpensOnceItIsHeld` |
| A project is ready as it is made, holding رأس المال alone (redix-api #193 R12); approving adds the general cash supplier, tells the manager and opens the permissions; a project is decided once (BR-34) | `projects.Create`, `projects.ApproveProject` | `TestUC012_R193_R12_R14_AProjectHoldsItsCapitalItemAloneFromItsRegistration`, `TestBR34_ApprovingAddsTheGeneralCashSupplierTellsTheManagerAndOpensThePermissions` |
| A rejection says why, once, and each decision is in the History table (AC-52.2) | `projects.RejectProject`, `history.Write` | `TestAC52_2_TheAdminRejectsAProjectSayingWhy` |
| A project manager cannot take over the admin | `users.mayChange`, `users.Create` | `TestBR33_ALoginIsChangedOnlyByWhoManagesEveryProjectItIsInAndNeverTheAdmins`, `TestR190_D11_SomeoneAlreadyInREDIXIsAddedByTheirEmail` |

## On the web (redix-api #164, #190 R15)

The project menu's «تسجيل مشروع جديد», and a newcomer's empty list, open the form in a tab of its own: the project, its units and partners added one at a time (UC-006); the person registering is its manager. Sending calls `projects.Create`, the rule `POST /projects` calls. Its pages are in `go-backend/web` (`register.go`, `register.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/registerProject` | The form, in its tab | `200` the tab's content |
| `POST /register/{list}` | Adds the unit or partner typed (`unitName`, `partnerName`), or removes the one at `remove`, among those sent (`unit`, `partner`) | `200` the list alone; `404` for a list the form has not |
| `POST /register` | Sends the project for approval | `200` the form emptied, saying the project waits for the admin, the project menu beside it holding it; or as typed with the refusal's words |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Registering is a signed-in person's alone (redix-api #190 R15) | `web.site.working` | `TestWeb_R164_R190_R15_RegisterNewProjectIsASignedInPersonsAlone` |
| A refusal answers the app's words and keeps what was typed | `web.site.register` | `TestWeb_R164_ARefusalAnswersTheFormWithTheAppsWordsAndKeepsWhatWasTyped` |
| Add and Remove answer the list alone; a blank is not added | `web.site.listed` | `TestWeb_R164_AddAndRemoveAnswerTheListAlone` |
| A person registers a project they manage, holding رأس المال alone; a name it may not have is refused in the app's words (UC-006, redix-api #193 R12) | `projects.Create` | `TestWeb_R164_R193_R12_UC006_ASignedInPersonRegistersAProjectTheyManage` |
