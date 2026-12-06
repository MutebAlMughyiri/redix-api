[Documentation](../README.md) › UC-006

# UC-006: Manage projects and units

**What it is for:** starting a project with its units, correcting their names, removing a unit added by mistake, and freezing the project when it is finished (FR-04, BR-38).
**Who uses it:** whoever registers a project becomes its first project manager (UC-066); whoever holds `ManageProject` in it, which Finance does, renames it, adds, renames and deletes units, and closes it (UC-009).
**Issue:** redix-api #24; the app side is redix-app #26.

## Endpoints

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `GET /projects` | The caller's projects with their units, running ones first, then the newest (UC-008); each says `isInactive`, true for one he is inactive in, which holds no permissions (redix-api #126) | `200` the projects |
| `POST /projects` | Registers a project from a name, a start date and its units, all or nothing, with the caller as its first manager, waiting for approval. It starts with no item; approving it adds the five fixed columns (UC-012, UC-013, redix-api #193 R34, #196 R7) | `201` the project; `400` `invalidName`; `400` for a missing field |
| `POST /projects/{projectId}/units` | Adds a unit at the end of the project's list | `200` the project; `400` `invalidName`; `409` `projectFinished` or `unitNameTaken`; `403` without `ManageProject` in it |
| `PUT /projects/{projectId}` with `{ name }` | Renames the project while it is open (BR-38) | `200` the project; `400` `invalidName`; `409` `projectFinished`; `403` without `ManageProject` in it |
| `PUT /projects/{projectId}/description` with `{ description }` | Keeps the project's description while it is open, trimmed; empty clears it (redix-api 93) | `200` the project; `400` `invalidDescription` over 2,000 characters; `409` `projectFinished`; `403` without `ManageProject` in it |
| `PUT /projects/{projectId}/time-zone` with `{ timeZone }` | Puts the project in a zone of the list, the one its entries' today is counted in (redix-app #107) | `200` the project; `400` `unknownTimeZone` for one not on the list; `409` `projectFinished`; `403` without `ManageProject` in it |
| `GET /time-zones` | The zones a project may be in, Asia/Riyadh first, each with the word of its city and how far it is ahead of UTC now | `200` |
| `PUT /projects/{projectId}/units/{unitId}` with `{ name }` | Renames a unit while the project is open (BR-38) | `200` the project; `400` `invalidName`; `409` `projectFinished`, `unitNameTaken` or `sharedUnit`; `404` outside the project; `403` as above |
| `DELETE /projects/{projectId}/units/{unitId}` | Deletes a unit while the project is open: nothing spends against a unit, since expenses and contracts belong to the project (BR-38, redix-api #96) | `200` the project; `409` `projectFinished`; `404` outside the project |
| `POST /projects/{projectId}/close` | Closes a finished project | `200` the project; `409` `projectFinished` when already closed, or `pendingEntries` while entries wait for approval; `403` without `ManageProject` in it |

A project answers as `{ id, name, startDate, status, rejectionReason, description, units: [{ id, name }], permissions, timeZone, utcOffsetMinutes }`, with `status` `pendingApproval`, `rejected`, `active` or `finished`.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A project is in Asia/Riyadh until its manager puts it in another zone of the list; its entries' today is counted there, every moment staying UTC; a change is a History line, written once (redix-app #107, D1, D3) | `projects.Routes.setTimeZone`, `zones.Of` | `projects_test.ManageProjectsAndUnitsTest.aManagerPutsTheProjectInAZoneOfTheList, `ManageProjectsAndUnitsTest.onlyAZoneOfTheListOnlyByItsManagerOnlyWhileOpen`, `ManageProjectsAndUnitsTest.theZonesOfferedComeWithTheirCityAndOffset` |
| A project's description is kept for everyone in it, trimmed, and in the History table; an empty one clears it (redix-api 93) | `projects.Routes.describe` | `ManageProjectsAndUnitsTest.moreInfoADescriptionIsKeptForEveryoneInTheProjectAndInTheHistory`, `ManageProjectsAndUnitsTest.moreInfoAnEmptyDescriptionClearsIt`, `ManageProjectsAndUnitsTest.moreInfoADescriptionOf2000CharactersIsKeptAndOneLongerIsRefused` |
| A description has at most 2,000 characters, when written and when the project is made or registered | `projects.Routes.describe` | `ManageProjectsAndUnitsTest.moreInfoADescriptionIsKeptForEveryoneInTheProjectAndInTheHistory`, `ManageProjectsAndUnitsTest.moreInfoAnEmptyDescriptionClearsIt`, `ManageProjectsAndUnitsTest.moreInfoADescriptionOf2000CharactersIsKeptAndOneLongerIsRefused`, `ManageProjectsAndUnitsTest.aBadUnitNameCreatesNothing`, `ManageProjectsAndUnitsTest.aRequestMissingAFieldIsABadRequest`, `ManageProjectsAndUnitsTest.aNewProjectCannotRepeatAUnitsNameAndSavesNothing`, `RegisterAProjectAndApproveItTest.aBadFieldCreatesNothing` |
| Only `ManageProject` describes a project, and only while it is open (AC-04.1) | `access.ManageProject`, `projects.Routes.describe` | `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects`, `ManageProjectsAndUnitsTest.aFinishedProjectIsReadOnlyAndStaysListed`, `ManageProjectsAndUnitsTest.aFinishedProjectRefusesRenamesAndDeletions` |
| A description can be written when a project is made, and the admin reads it before deciding | `projects.startRequest`, `registeredView` | `ManageProjectsAndUnitsTest.whoeverStartsAProjectManagesIt`, `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission`, `RegisterAProjectAndApproveItTest.aNewcomerSignsInRegistersAProjectAndManagesIt`, `RegisterAProjectAndApproveItTest.theAdminSeesWhatIsNeededToDecide` |
| A project keeps its units, in the order given | `projects.newProject`, `projects.Routes.addUnit` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName` |
| A bad unit name refuses the whole project and saves nothing | `projects.Routes.create` | `ManageProjectsAndUnitsTest.aBadUnitNameCreatesNothing`, `ManageProjectsAndUnitsTest.aRequestMissingAFieldIsABadRequest`, `ManageProjectsAndUnitsTest.aNewProjectCannotRepeatAUnitsNameAndSavesNothing`, `RegisterAProjectAndApproveItTest.aBadFieldCreatesNothing` |
| A request missing a field answers 400, in every environment | `web.Read` | `ManageProjectsAndUnitsTest.aBadUnitNameCreatesNothing`, `ManageProjectsAndUnitsTest.aRequestMissingAFieldIsABadRequest`, `ManageProjectsAndUnitsTest.aNewProjectCannotRepeatAUnitsNameAndSavesNothing`, `RegisterAProjectAndApproveItTest.aBadFieldCreatesNothing` |
| A unit is added to a running project at the end of its list | `projects.Routes.addUnit` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName` |
| A finished project is read-only and stays listed, so its reports stay available (AC-04.1) | `access.Gate.Changes`, `projects.Routes.close` | `ManageProjectsAndUnitsTest.aFinishedProjectIsReadOnlyAndStaysListed`, `ManageProjectsAndUnitsTest.aFinishedProjectRefusesRenamesAndDeletions` |
| A project and a unit are renamed while the project is open; a rename takes no other unit's name and may keep its own; the History table shows old and new (BR-38, BR-37) | `projects.Routes.rename`, `projects.Routes.renameUnit`, `history.Changed` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName`, `ManageProjectsAndUnitsTest.aProjectOrAUnitIsRenamedOnlyToAnAcceptableName`, `ManageProjectsAndUnitsTest.aProjectOrAUnitNeedsANameOfAtMost100Characters` |
| A unit is deleted whatever expenses and contracts the project holds, since they name no unit; the History table keeps what it was (BR-38) | `projects.Routes.deleteUnit` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName` |
| A unit added after a deletion still goes last | `projects.Routes.addUnit` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName` |
| A finished project refuses them all, a unit of another project is 404, and only whoever holds `ManageProject` does them | `access.Gate.Changes`, `projects.Map` | `ManageProjectsAndUnitsTest.aFinishedProjectIsReadOnlyAndStaysListed`, `ManageProjectsAndUnitsTest.aFinishedProjectRefusesRenamesAndDeletions`, `ManageProjectsAndUnitsTest.onlyWhoeverManagesTheProjectRenamesAndDeletes`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aUserSeesOnlyTheirProjects` |
| A project with entries waiting for approval cannot be closed; drafts and decided entries hold nothing open, and another project's entries nothing here (BR-35) | `projects.Routes.close` | `ManageProjectsAndUnitsTest.aProjectWithEntriesWaitingForApprovalCannotBeClosed`, `ManageProjectsAndUnitsTest.onlyEntriesWaitingForApprovalHoldAProjectOpen`, `ManageProjectsAndUnitsTest.anEntryWaitingInAnotherProjectHoldsThisOneOpenNoMore` |
| The status travels by its glossary name, `active` or `finished` | `projects.statusNames` | `ManageProjectsAndUnitsTest.aFinishedProjectIsReadOnlyAndStaysListed`, `ManageProjectsAndUnitsTest.aFinishedProjectRefusesRenamesAndDeletions` |
| A unit's name cannot repeat inside its project, compared trimmed; projects may repeat a name, because each is separate (BR-37, BR-33) | `projects.Routes.addUnit` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName`, `ManageProjectsAndUnitsTest.aBadUnitNameCreatesNothing`, `ManageProjectsAndUnitsTest.aRequestMissingAFieldIsABadRequest`, `ManageProjectsAndUnitsTest.aNewProjectCannotRepeatAUnitsNameAndSavesNothing`, `RegisterAProjectAndApproveItTest.aBadFieldCreatesNothing`, `ManageProjectsAndUnitsTest.projectsMayRepeatANameAndEachTheirUnitsNames`, `ManageProjectsAndUnitsTest.aUnitsNameCannotRepeatInItsProjectComparedTrimmed` |
| A project or a unit needs a name of 1 to 100 characters, spaces around it trimmed | `projects.newProject` | `ManageProjectsAndUnitsTest.aProjectOrAUnitIsRenamedOnlyToAnAcceptableName`, `ManageProjectsAndUnitsTest.aProjectOrAUnitNeedsANameOfAtMost100Characters` |
| Whoever registers a project manages it | `projects.addWithManager` | `ManageProjectsAndUnitsTest.whoeverStartsAProjectManagesIt`, `RegisterAProjectAndApproveItTest.aWaitingProjectGivesNoPermission` |
| Creating a project, adding a unit and closing a project are in the History table | `projects.addWithManager`, `projects.Routes.change`, `history.Changed` | `ManageProjectsAndUnitsTest.aRunningProjectIsRenamedAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitIsRenamedInPlaceAndTheHistoryShowsBothNames`, `ManageProjectsAndUnitsTest.aUnitNothingUsesIsDeletedAndTheHistoryKeepsWhatItWas`, `ManageProjectsAndUnitsTest.addingAUnitIsInTheHistoryWithItsName`, `ManageProjectsAndUnitsTest.aFinishedProjectIsReadOnlyAndStaysListed`, `ManageProjectsAndUnitsTest.aFinishedProjectRefusesRenamesAndDeletions` |

## On the web: More info (redix-api #175)

The web's More info is the app's screen in the shell, its item in the side menu for everyone in the project: the project's name, its start date and status, said read only once finished; its time zone with its distance from UTC; its units; its description. Whoever manages the project, in a project not finished, also has what the app's menus offer, each asked in the details panel: Rename, the time zone chosen from those REDIX offers, Add unit, a unit's Rename and Delete asked first, the description to edit with its hint, saved in place, and Close the project asked first with what closing does. Each keeps through the rule the app's route runs: `projects.RenameProject`, `SetTimeZone`, `AddUnit`, `RenameUnit`, `DeleteUnit`, `DescribeProject`, `CloseProject`, run through the shared changes.Writer, each refusal raised with its own status. A new name shows at once in the top bar, the side menu and the project list. Its pages are in `go-backend/web` (`projectinfo.go`, `projectinfo.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/projectInfo` | More info | `200` the tab's content |
| `GET /details/project-info/{asking}` | A form in the details panel: `rename`, `timeZone`, `unit` (with `?unit=` a unit's Rename), `deleteUnit?unit=`, `close` | `200` the form; `404` without ManageProject, or for a form or a unit there is none of |
| `POST /project-info/{asking}` | Keeps the form's `value` - the name, the time zone, a unit's name (`unit` for one renamed), the description (`describe`) - or deletes a unit, or closes the project | `200` More info with the project's name beside it, the panel closed; the description in place, saying it was saved; or the form saying why not; `403` without ManageProject; `404` for a form or a unit there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| More info shows the project as the app's screen, its changes only for whoever manages it | `web.page.mayManageProject` | `redixweb.ProjectInfoTest.moreInfosRenameAddUnitAndTheDescriptionAreKeptAsTheAppsDialogs` |
| Rename, the time zone, Add unit, a unit's Rename and Delete, the description and Close as the app's dialogs: a name of 1 to 100 letters, a time zone REDIX offers, no two units of one name, at most 2,000 letters of description, no close while an entry waits (AC-04.1) | `projects.RenameProject`, `SetTimeZone`, `AddUnit`, `RenameUnit`, `DeleteUnit`, `DescribeProject`, `CloseProject` | `redixweb.ProjectInfoTest.moreInfosRenameAddUnitAndTheDescriptionAreKeptAsTheAppsDialogs`, `redixweb.ProjectInfoTest.aProjectsTimeZoneIsChosenAmongTheApisOwn` |
| A closed project reads only, and More info offers no change (AC-04.1) | `projects.changeProject` | `redixweb.ProjectInfoTest.closeTheProjectAskedFirstLeavesItReadOnly` |
| More info's changes are for whoever manages the project; a failing database answers 500 | `web.site.keepProjectInfo` | - |

## On the web: Registered projects (redix-api #175)

Registered projects is the app's screen in a tab, from Settings, for whoever approves the projects people register: each project waiting, the earliest start first, from `projects.WaitingOf`, the function `GET /projects/registered` answers - its name, start date and units, who registered it with their email and mobile, its description - with Approve, through `projects.ApproveProject`, and Reject, asking the reason in the details panel, through `projects.RejectProject`, the rules the app's routes run. Anyone else sees its title only. Its pages are in `go-backend/web` (`registered.go`, `registered.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/registered` | Registered projects | `200` the tab's content |
| `GET /details/registered/{id}/reject` | Reject's sheet | `200` the panel; `404` without ApproveProjects, or for no project waiting with that id |
| `POST /registered/{id}/approve`, `…/reject` | Approves the project, or rejects it with `reason` | `200` Registered projects again; a rejection refused keeps its sheet; `403` without ApproveProjects; `404` for an action there is none of, or no project waiting |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Registered projects lists each project waiting; Approve approves it, Reject asks a reason of 1 to 500 letters and rejects it; both are for whoever approves projects (BR-34) | `projects.WaitingOf`, `projects.ApproveProject`, `projects.RejectProject` | `redixweb.RegisterAProjectTest.aRegistrationWaitsForTheAdminAndItsManagerFollowsItInTheirList`, `redixweb.RegisterAProjectTest.rejectingARegisteredProjectAsksForAReason` |

## Left to later use cases

| What | Use case |
| --- | --- |
| Refusing new entries and approvals in a finished project | Each entry use case, through `access.Gate.Changes`, which answers `projectFinished` |
