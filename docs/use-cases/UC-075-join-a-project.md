[Documentation](../README.md) › UC-075

# UC-075: Join a project by its UUID

**What it is for:** letting someone into a project that already exists, once whoever manages its people agrees (redix-api #202).
**Who uses it:** anyone signed in asks; whoever holds `ApproveJoinRequests` or `RejectJoinRequests` in the project decides, each its own (redix-api #208 R3). The admin neither asks nor is added (BR-29), and decides only in a project it registered, which it manages with every permission (findings row 524).
**Issue:** redix-api #202; the app side is redix-app's UC-075.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /join-requests` with `{ projectId }` | Any session | `201` the request, replacing the caller's waiting one to that project; `400` `invalidProjectId`; `404` `noSuchProject` for a UUID naming no approved project; `409` `alreadyInProject`; `403` `adminNotAdded` for the admin |
| `GET /join-requests/mine?take=&before=` | Any session | `200` the caller's waiting and rejected requests, newest first, each with `projectId`, `askedAt`, `status` and `rejectionReason`, and no project name. A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `DELETE /join-requests/{requestId}` | Any session, its own | `200`: a waiting request withdrawn, a rejected one dismissed; `404` for one not theirs, or approved |
| `GET /projects/{projectId}/join-requests?take=&before=` | `SeeJoinRequests` | `200` the waiting requests, oldest first, with `displayName`, `email`, `mobile` and `askedAt`. A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `POST /projects/{projectId}/join-requests/{requestId}/approve` with `{ permissions, roleName, unseenTableIds }` | `ApproveJoinRequests` | `200`: the person holds `ReadProject` and what was ticked, as `POST /projects/{projectId}/users` gives (UC-008); `400` `invalidRoleName`, `invalidPermission`, `unknownTable`; `404`; `409` `alreadyInProject` for someone let in meanwhile |
| `POST /projects/{projectId}/join-requests/{requestId}/reject` with `{ reason }` | `RejectJoinRequests` | `200`; `400` `reasonRequired`, `invalidReason` past 500 characters; `404` |

## Rules

| Rule | Enforced by |
| --- | --- |
| A request asks; it gives nothing until approved | `users.AskToJoin`, `access.Book.Of` |
| A UUID that is not one, one naming no project, a project waiting for the admin and a rejected one answer alike, and nothing is kept, so a UUID tells nothing of what is behind it | `users.AskToJoin`, the `IsJoinable` query |
| Someone already in the project, active or not, is refused; so is the admin | `users.AskToJoin`, `users.outside`; proven by `JoinAProjectTest.aUuidOutsideAnswersAlikeAndNothingIsKept`, `JoinAProjectTest.anInactiveMemberIsRefusedAsOneAlreadyInTheProject` (#202 R11) |
| One waiting request per person and project; asking again replaces it | `ix_join_requests_project_id_user_id_waiting`, `users.AskToJoin` |
| Whoever holds `ApproveJoinRequests` approves and `RejectJoinRequests` rejects; approving lets the person in exactly as adding them by email does | `users.ApproveJoin`, the one write path `users.change.join` that `users.Create` shares |
| Asking tells the holders of `ApproveJoinRequests` and no one else (redix-api #208 D8); approving and rejecting tell the person; a rejection names no project | `notifications.JoinRequested`, `JoinRequestApproved`, `JoinRequestRejected`; the `NotificationsOf` query; proven by `JoinAProjectTest.aJoinRequestTellsTheHoldersOfApprovingJoinsAndNoOneElse` |
| A request decided or withdrawn is read in the bell of every approver it waited for (UC-036, the owner, 28 Dec 2026) | `users.closeJoin`, `users.removeJoin`, `notifications.Settle`; proven by `JoinAProjectTest.aRequestToJoinDecidedIsReadForEveryApproverItWaitedFor`, `JoinAProjectTest.aRequestToJoinWithdrawnIsReadForEveryApproverItWaitedFor` |
| Asking, withdrawing, approving and rejecting each write a History line | `history.Write`, table `JoinRequests`; proven by `JoinAProjectTest.approvingLetsThePersonInHoldingWhatWasTickedAsAddingThemByEmailDoes`, `JoinAProjectTest.withdrawingAndRejectingEachWriteAHistoryLine` (#202 R15) |
| redix-api #208 D20: approving asks what adding a person asks for what it ticks: `GrantPermissions` for a permission past the seven, `TickTables` for a table left unticked, `NameRoles` for a role name; `403` without it | `users.Ticks.checked`, proven by `JoinAProjectTest.approvingAJoinPastTheSevenAsksToGrantPermissionsATableLeftUntickedToTickTablesAndARoleNameToNameRoles` |
| redix-api #202 G1: a finished project still accepts requests, its records staying readable as its More info does | `users.AskToJoin`, the `IsJoinable` query; proven by `JoinAProjectTest.aFinishedProjectStillAcceptsRequestsToJoin` |
| redix-api #202 G3: someone added by email while their request waits is refused on approval `409` `alreadyInProject`, and a rejection still closes the request | `users.ApproveJoin`; proven by `JoinAProjectTest.someoneAddedByEmailWhileTheirRequestWaitsIsNotApprovedAgainAndARejectionStillClosesIt` |
| redix-api #202 R13: the approver sees who asks: their name, email and mobile, and when | `users.WaitingJoinsOf`; proven by `JoinAProjectTest.approvingLetsThePersonInHoldingWhatWasTickedAsAddingThemByEmailDoes` |
| redix-api #202 R16: the app and the web check the UUID's form before sending, and the API checks it again, `400` `invalidProjectId` | `users.AskToJoin`; proven by `JoinAProjectTest.aUuidOutsideAnswersAlikeAndNothingIsKept`, `redixweb.JoinAProjectTest.accessExistingProjectSendsAUuidAMalformedOneRefusedBeforeSendingAndTheMenuShowsItWaitingWithNoName` |
| redix-api #202 G2: approving keeps the role name typed and the tables left unticked, on the web as through the API | `users.ApproveJoin`, `web/users.holdingTicks`; proven by `redixweb.JoinAProjectTest.approvingKeepsTheRoleNameTypedAndTheTableLeftUnticked` |
| redix-api #235 R5: on the web, scrolling to the end of Join requests adds the page after the last request shown, with no Show more button | `web/users.site.joinRequestsNext`, `web/shell.NextPageMark`; proven by `redixweb.JoinAProjectTest.scrollingToTheEndOfJoinRequestsAddsTheRequestsAfterTheLastOneShownAndTheMarkGoesOnceNoneIsLeft` |

A request keeps its statuses in `lk_permission_request_status`, as a permission request does (UC-009). An approved request stays as History reads it; the person's list shows only the waiting and the rejected, and a dismissed one is deleted.

## On the web

The project menu holds «الوصول لمشروع قائم» below «تسجيل مشروع جديد», opening the ask form, and the person's own requests under their projects: a waiting one says so over the UUID typed, with «سحب الطلب»; a rejected one says why, with «إخفاء». «طلبات الانضمام» stands in the side menu's More, gray without `SeeJoinRequests` (redix-api #208 R1); «موافقة» opens the request with New user's ticks, and «رفض» asks why in the details panel. More info shows the project's UUID with «نسخ رقم المشروع» for everyone in it.

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/joinProject` | Access existing project, from the project menu beside Register new project | `200` the tab |
| `POST /join` | Sends `projectId` through `users.AskToJoin` | `200` the form emptied, saying the request waits, the project menu beside it holding it; `200` as typed, saying why not in the app's words |
| `DELETE /join-request/{id}` | Withdraws the caller's waiting request, or dismisses a rejected one, through `users.RemoveJoinRequest` | `200` the project menu in place |
| `GET /tab/joinRequests` | Join requests, under More, for whoever holds SeeJoinRequests | `200` the tab |
| `GET /tab/joinRequest?request=` | A request's approval: who asks, the role name and the ticks | `200` the tab |
| `POST /join-request/{id}/approve` | Lets the person in, holding what was ticked, through `users.ApproveJoin` | `200` Join requests in front, saying so; `200` the approval saying why, when refused; `403` without ApproveJoinRequests; `404` for a request gone |
| `GET /details/join-request/{id}/reject`, `POST /join-request/{id}/reject` | Reject's sheet, then the reason through `users.RejectJoin` | `200` the sheet, then Join requests in front, saying so; `200` the sheet saying why, when refused; `403` without RejectJoinRequests; `404` for a request gone |
