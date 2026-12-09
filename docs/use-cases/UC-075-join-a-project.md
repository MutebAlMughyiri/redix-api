[Documentation](../README.md) › UC-075

# UC-075: Join a project by its UUID

**What it is for:** letting someone into a project that already exists, once whoever manages its people agrees (redix-api #202).
**Who uses it:** anyone signed in asks; whoever holds `ApproveJoinRequests` or `RejectJoinRequests` in the project decides, each its own (redix-api #208 R3). The admin neither asks nor is added (BR-29).
**Issue:** redix-api #202; the app side is redix-app's UC-075.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /join-requests` with `{ projectId }` | Any session | `201` the request, replacing the caller's waiting one to that project; `400` `invalidProjectId`; `404` `noSuchProject` for a UUID naming no approved project; `409` `alreadyInProject`; `403` `adminNotAdded` for the admin |
| `GET /join-requests/mine` | Any session | `200` the caller's waiting and rejected requests, newest first, each with `projectId`, `askedAt`, `status` and `rejectionReason`, and no project name |
| `DELETE /join-requests/{requestId}` | Any session, its own | `200`: a waiting request withdrawn, a rejected one dismissed; `404` for one not theirs, or approved |
| `GET /projects/{projectId}/join-requests` | `SeeJoinRequests` | `200` every waiting request, oldest first, with `displayName`, `email`, `mobile` and `askedAt` |
| `POST /projects/{projectId}/join-requests/{requestId}/approve` with `{ permissions, roleName, unseenTableIds }` | `ApproveJoinRequests` | `200`: the person holds `ReadProject` and what was ticked, as `POST /projects/{projectId}/users` gives (UC-008); `400` `invalidRoleName`, `invalidPermission`, `unknownTable`; `404`; `409` `alreadyInProject` for someone let in meanwhile |
| `POST /projects/{projectId}/join-requests/{requestId}/reject` with `{ reason }` | `RejectJoinRequests` | `200`; `400` `reasonRequired`, `invalidReason` past 500 characters; `404` |

## Rules

| Rule | Enforced by |
| --- | --- |
| A request asks; it gives nothing until approved | `users.AskToJoin`, `access.Book.Of` |
| A UUID that is not one, one naming no project, a project waiting for the admin and a rejected one answer alike, and nothing is kept, so a UUID tells nothing of what is behind it | `users.AskToJoin`, the `IsJoinable` query |
| Someone already in the project, active or not, is refused; so is the admin | `users.AskToJoin`, `users.outside` |
| One waiting request per person and project; asking again replaces it | `ix_join_requests_project_id_user_id_waiting`, `users.AskToJoin` |
| Whoever holds `ApproveJoinRequests` approves and `RejectJoinRequests` rejects; approving lets the person in exactly as adding them by email does | `users.ApproveJoin`, the one write path `users.change.join` that `users.Create` shares |
| Asking tells the project's user managers; approving and rejecting tell the person; a rejection names no project | `notifications.JoinRequested`, `JoinRequestApproved`, `JoinRequestRejected`; the `NotificationsOf` query |
| Asking, withdrawing, approving and rejecting each write a History line | `history.Write`, table `JoinRequests` |

A request keeps its statuses in `lk_permission_request_status`, as a permission request does (UC-009). An approved request stays as History reads it; the person's list shows only the waiting and the rejected, and a dismissed one is deleted.

## On the web

The project menu holds «الوصول لمشروع قائم» below «تسجيل مشروع جديد», opening the ask form, and the person's own requests under their projects: a waiting one says so over the UUID typed, with «سحب الطلب»; a rejected one says why, with «إخفاء». «طلبات الانضمام» stands in the side menu's More, gray without `SeeJoinRequests` (redix-api #208 R1); «موافقة» opens the request with New user's ticks, and «رفض» asks why in the details panel. More info shows the project's UUID with «نسخ رقم المشروع» for everyone in it.
