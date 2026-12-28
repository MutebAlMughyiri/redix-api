[Documentation](../README.md) › [Use cases](../README.md) › UC-036

# UC-036: Tell people what happened

**Purpose:** whoever decides entries learns that one waits, and whoever entered it learns the decision. A manager learns what the admin decided about their project.

**Who uses it:** everyone signed in, each reading only their own.

| Route | What it does |
| --- | --- |
| `GET /notifications` | What the caller was told, the latest 100, newest first, about projects they still have |
| `POST /notifications/{id}/read` | Marks one of theirs as seen |

A notification holds a kind, not text, so its words come from the app in the reader's language. `entryId` is empty when it is about the project itself: only a notification about an entry has a row of `notification_entries`, so the database refuses one naming an entry that is not (findings row 214). `entryNumber` is that entry's number, 0 for none: a notification about an entry names the entry by it, in `notifications.<kind>Numbered`, and never its amount, which a lock screen would show (the owner, 28 Dec 2026, `Kind.TextIn`).

Each notification is also pushed to its person's signed-in phones (below, redix-api #53), and mailed as they choose (UC-077).

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 363: a notification is written and forgotten by its own package alone - `Tell`, `TellOfEntry`, `ForgetEntry` - whichever package tells it; who may be told of an entry stays the entry's rule (#106 R11) | `notifications.Tell`, `notifications.TellOfEntry`, `notifications.ForgetEntry` | the entries', users' and projects' notification tests |
| AC-20.1, FR-20: sending an entry tells whoever decides, and not who sent it | `entries.tell` | `TellPeopleWhatHappenedTest.sendingAnEntryTellsWhoeverDecidesAndNotWhoSentIt` |
| A draft tells nobody; sending it later does | `entries.Record`, `entries.Routes.submit` | `TellPeopleWhatHappenedTest.savingADraftTellsNobody`, `TellPeopleWhatHappenedTest.sendingADraftLaterTellsWhoeverDecides` |
| AC-20.1, FR-20: a decision tells the entry's author | `entries.tell` | `TellPeopleWhatHappenedTest.approvingTellsItsAuthor`, `TellPeopleWhatHappenedTest.rejectingTellsItsAuthor`, `TellPeopleWhatHappenedTest.nobodyIsToldOfTheirOwnDecision` |
| Nobody is told of their own act: an entry they send or decide, a project they register or decide, a permission request they ask or decide (the owner, 28 Dec 2026) | `notifications.told`, the change's actor | `TellPeopleWhatHappenedTest.approvingTellsItsAuthor`, `TellPeopleWhatHappenedTest.rejectingTellsItsAuthor`, `TellPeopleWhatHappenedTest.nobodyIsToldOfTheirOwnDecision`, `TellPeopleWhatHappenedTest.theAdminIsToldNothingOfTheirOwnProjectRegisteredNorOfTheirDecisionOnIt`, `AskForAPermissionChangeTest.nobodyIsToldOfTheirOwnPermissionRequestNorOfTheirOwnDecisionOnIt` |
| The admin's decision tells the project's manager | `notifications.TellHolders` | `TellPeopleWhatHappenedTest.theAdminsDecisionTellsTheManagerOfTheProject` |
| A notice waiting for a decision, an entry, a permission request, a request to join or a project registered, is read for everyone it was told to once it is decided or withdrawn, the decider's own too (the owner, 28 Dec 2026) | `notifications.Settle`, the `SettleNotices` query; a request's notice names it in `notification_requests` (`notifications.TellHoldersOfRequest`) | `TellPeopleWhatHappenedTest.anEntryDecidedIsReadForEveryDeciderItWaitedFor`, `TellPeopleWhatHappenedTest.aProjectDecidedIsReadForTheAdminItWaitedFor`, `AskForAPermissionChangeTest.aPermissionRequestDecidedIsReadForEveryHolderItWaitedFor`, `AskForAPermissionChangeTest.aPermissionRequestWithdrawnIsReadForEveryHolderItWaitedFor`, `JoinAProjectTest.aRequestToJoinDecidedIsReadForEveryApproverItWaitedFor`, `JoinAProjectTest.aRequestToJoinWithdrawnIsReadForEveryApproverItWaitedFor` |
| Only your own can be marked seen | `notifications.Map` | `TellPeopleWhatHappenedTest.markingOneReadChangesOnlyYourOwn` |
| Deleting an entry takes what was told about it | `entries.Delete` | `TellPeopleWhatHappenedTest.deletingADraftTakesWhatWasToldAboutIt` |
| Someone who left a project no longer sees it (BR-33) | `notifications.Map` | `TellPeopleWhatHappenedTest.someoneWhoLeftAProjectIsNoLongerToldOfIt` |
| A kind told outside its project is listed though the person holds nothing in it: a rejected request to join (redix-api #202 G6) and a project registered, told to the admins (UC-066) | `Kind.IsForOutsiders`, the `NotificationsOf` query | `RegisterAProjectAndApproveItTest.aProjectRegisteredTellsTheAdminItWaits` |
| Someone removed from a project, or made inactive in it, is told nothing of it, not even the decision on their own entry or request; only a kind told outside a project still reaches them (UC-007 R5, redix-api #225 row 586, the owner, 28 Dec 2026) | `notifications.told`, the `AddNotification` query | `TellPeopleWhatHappenedTest.someoneMadeInactiveInAProjectIsNotToldOfIt`, `TellPeopleWhatHappenedTest.someoneRemovedFromAProjectIsToldNothingOfTheDecisionOnTheirEntry`, `TellPeopleWhatHappenedTest.someoneMadeInactiveIsToldNothingOfTheDecisionOnTheirEntry` |
| Nobody reads them without signing in | The fallback policy | `TellPeopleWhatHappenedTest.nobodyReadsThemWithoutSigningIn` |
| A notification about an entry names it in a row of its own, and one about the project has none; the database refuses an entry that is not (findings row 214) | `entries.tell`, `notification_entries` | `TellPeopleWhatHappenedTest.theAdminsDecisionTellsTheManagerOfTheProject` |
| A notification names a project the database knows (findings row 213) | The foreign key `notifications.project_id` → `projects.id`, `db/migrations/00074_baseline.sql` | - |

## Pushed to the phone (redix-api #53)

A push is the bell's notification delivered to its person's signed-in phones once the change that told it commits: the same words, and tapping it does what its row does. Each phone keeps its token with the service it was handed it by, Firebase Cloud Messaging on a phone with Google's services and Huawei Push Kit on one without, and the language its app is set to, sent as `Accept-Language` with the token. Firebase's token is the phone's Firebase installation ID, sent as the message's `fid`, which replaces the registration token Google has deprecated (16 Dec 2026). The push's title is the project's name, its text the kind's words from the translations in that language, and its data the bell row as `GET /notifications` answers it, whole under `row` through either service, so the app opens it as the row (D3, D4, D5). Only `push` names either service (R5).

| Route | Needs | Answers |
| --- | --- | --- |
| `PUT /me/push` with `{ service: firebase \| huawei, token }` and the app's language as `Accept-Language` | Any session | `204`, the token kept as the calling phone's, moved from another device that kept it (G6); `400` `invalidPushService` for another service; `400` `invalidPushToken` for an empty token or one over 4,096 characters |

| Rule | Text | Enforced by | Proved by |
| --- | --- | --- | --- |
| R1 | When an entry is sent, whoever decides it is told on their phone; when it is approved or rejected, whoever recorded it (FR-20) | `notifications.told`, `notifications.Courier` | `PushNotificationsTest.anEntrySentIsPushedToWhoeverDecidesIt`, `aDecisionIsPushedToWhoeverRecordedTheEntry` |
| R2 | Every kind the bell keeps is pushed, through Firebase or Huawei Push Kit as the phone kept its token | `notifications.Courier`, `push.SendersOf` | `aDecisionIsPushedToWhoeverRecordedTheEntry`, `aTokenMovesToThePhoneThatKeepsItLast` |
| R3 | A push leaves only after the change that told it commits; a refused change sends nothing | `db.AfterEveryWrite`, `notifications.Courier` | `aRefusedChangePushesNothing` |
| R4 | Only a signed-in phone is pushed: a revoked device or an expired session gets nothing | the `PushesAfter` query | `aPhoneSignedOutIsPushedNothing` |
| R5 | The title is the project's name, REDIX in its place for a rejected request to join, whose project stays hidden (the owner, 28 Dec 2026), and the text the bell's words, an entry named by its number and never its amount (the owner, 28 Dec 2026), in the language of the phone's app, Arabic for one the words do not hold | `Courier.push`, `titleOf`, `Kind.TextIn`, `translations.Words`, `web.Language` | `anEntrySentIsPushedToWhoeverDecidesIt`, `eachPhoneIsPushedInItsAppsLanguage`, `aNoticeAboutAnEntryNamesItsNumberNeverItsAmount`, `aNoticeAboutNoEntryNamesNoNumber`, `redixweb.NotificationsTest.aNotificationAboutAnEntryNamesItsNumberNeverItsAmount`, `aRejectedRequestToJoinIsPushedTitledRedix`, `aRequestToJoinLetInIsPushedTitledItsProject` |
| R6 | A token its service calls gone is deleted; the person's other phones still get the push | `Courier.push`, the `ForgetPushToken` query | `aTokenItsServiceCallsGoneIsForgotten` |
| R7 | Tapping a push opens what its bell row opens, after sign-in when the session ended | the app's `NotificationOpening.open` (redix-app #52) | Patrol, redix-app's `pushes_test.dart` |
| R8 | With the app open, a push refreshes the bell's count instead of showing a banner | Push Kit told `foreground_show: false`, as Firebase does by itself; the app's `Pushes` (redix-app #52) | Patrol, redix-app's `pushes_test.dart` |
| R9 | A push through Huawei Push Kit is sent as an important work notice, `importance: NORMAL` and `category: WORK`, so it shows as a banner once AppGallery Connect approves REDIX's self-classification rights for work; until then Push Kit files it as news and marketing, low priority with no banner and a few a day per phone (the owner, 28 Dec 2026) | `push.huawei.Send`, `huaweiImportance`, `huaweiCategory` | `aHuaweiPushIsSentAsAnImportantWorkNotice` |

A notification told while the server was down is not pushed later: the courier starts at the newest row, the bell is the record and the push a nudge (G1). A service failing, other than calling a token gone, is logged and not retried (G3). An instance holding no keys for a service pushes nothing through it, and runs as before (D8): its settings are `Push__FirebaseKey`, the JSON key of a service account allowed to send pushes only, and `Push__HuaweiApp` with `Push__HuaweiSecret`, a Push Kit app's. `Push__Url` stands for both services' addresses, which the PC's dev and CI point at the tests' stand-in, never at Google or Huawei (R18). The web is not pushed, its bell being its own; the iPhone waits for REDIX's Apple team and its push key (D11).

Stored: `push_tokens`, one row per signed-in phone that kept a token, core side, gone with its device; the archive keeps it with the shared tables.

## On the web: Notifications (redix-api #175)

The web's Notifications is the app's bell and screen: Notifications in the top bar, counting what is unread beside it once the shell is drawn (D2), opens a tab, with or without a project, listing what the person was told from `notifications.ListOf`, the function `GET /notifications` answers: newest first, each in the app's words, bold while unread, its project and its day in the project's time, searched by words and project as the app's list is. A row opens what it is about, as the app's row does, and marks it read through `notifications.MarkRead`, the rule `POST /notifications/{id}/read` runs: its project chosen and, in the whole shell, Approvals for an entry sent, Permission requests for a request, My permissions for one decided, Home for the project itself, and Entries with the entry in the details panel for any other; one about a project the person may no longer open stays on Notifications, read. Its pages are in `go-backend/web` (`notifications.go`, `notifications.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/notifications?text=` | Notifications, searched | `200` the tab's content |
| `GET /notifications/count` | The top bar's count of what is unread, asked once the shell is drawn and every minute after, read from the access token alone (the owner, 28 Dec 2026) | `200` the count, hidden at none; `204` once the access token has run out, renewing nothing |
| `GET /notification/{id}/open` | Opens a notification, marked read | `200` the whole shell (`HX-Retarget`) with what it is about in front, or Notifications again, and the whole page to a browser opening it from an email; signed out, the sign-in, which opens it once signed in (UC-077 R10); `404` for one not the person's |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Notifications lists what the person was told as the app's screen, counts the unread in the top bar, and opening one marks it read and brings what it is about in front | `notifications.ListOf`, `notifications.MarkRead`, `web.noticeTabs` | `redixweb.NotificationsTest.aProjectsApprovalShowsInNotificationsCountedInTheTopBarAndOpeningItBringsTheProjectListInFrontAsTheAppsNotificationDoes` |
| The top bar's unread count is asked again every minute, and that never renews a session, so 10 minutes unused still end it (the owner, 28 Dec 2026; decisions, 25 Nov 2026) | `web.notificationsButton`, `web.noticesCount`, `web.accessed` | `redixweb.NotificationsTest.theUnreadCountIsAskedAgainEveryMinute`, `redixweb.NotificationsTest.theCountAskedEveryMinuteNeverRenewsASession` |
| The top bar's unread count is named «الإشعارات» for a screen reader, and keeps the name once a notification is opened and the count is drawn again (findings row 500) | `web.noticesCount` | `redixweb.NotificationsTest.theUnreadCountKeepsItsNameForAScreenReaderOnceANotificationIsOpened` |
| A notification about an entry opens Entries with the entry in the details panel | `entries.RowOf`, `web.page.details` | `redixweb.NotificationsTest.aNotificationAboutAnEntryOpensEntriesWithTheEntryInTheDetailsPanel` |
| A request to join opens Join requests, and a join approved the project's Home, as the app's notification does; a rejected join, naming no project the person may open, stays on Notifications (findings row 535) | `web.noticeTabs` | `redixweb.NotificationsTest.aRequestToJoinOpensJoinRequestsWithTheRequestInItsList`, `redixweb.NotificationsTest.aJoinApprovedOpensTheProjectsHomeForThePersonLetIn` |
| A failing database answers 500 | `web.site.openNotification` | - |
