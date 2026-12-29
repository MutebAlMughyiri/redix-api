[Documentation](../README.md) › UC-005

# UC-005: Keep the history

**What it is for:** knowing who did what to every record, and when, with the values before and after (FR-21, AC-21.1).
**Who uses it:** nobody directly: the API writes it on its own. «سجل المشروع» and «سجلي» read it (UC-069), and so do the accounts' and approvals' histories.
**Issue:** redix-api #23; no app side.

## The table

`History`, one row per action, never changed or deleted:

| Column | Holds |
| --- | --- |
| `Id` | The record's number, in the order records were written (`bigint` identity: an append-only log) |
| `At` | When it was done |
| `UserId` | Who did it |
| `Action` | What was done, by name (`history.Action`) |
| `table_name`, `record_id` | The record it was done to |
| `Before`, `After` | The values it changed, as JSON objects of column names and values; every value of a new record in `After`, with `{}` in `Before` |
| `trace_id` | The request that wrote it: its trace id (redix-api #150), the same on every line one request wrote, so they are read back as one action (UC-069); empty on the lines written before 18 Nov 2026 |

## Recorded today

Every change records its line. The table lists the actions on logins and on a project's start; what each table's lines are in a project's history is UC-069's table.

| Action | When | Record | Values |
| --- | --- | --- | --- |
| `SignIn` | A user signs in with a code (UC-002) | The user | None: the record itself says it happened |
| `SignInByFingerprint` | A session that had ended unused is opened again by the phone's fingerprint or face (UC-011, redix-api #190 R8) | The user | None |
| `SignInByGoogle` | A user signs in with the Google account holding their email (UC-002, redix-api #190 R20) | The user | None |
| `SignOut` | A user signs out of a device (UC-062) | The user | None: the record itself says it happened |
| `Create`, `Update` | A user is made as they are added to a project, or as an email no account holds signs in first (UC-002, UC-008), or their name, mobile or email changes (UC-007, UC-010); `Disable` and `Enable` on a user are the login-wide switch before redix-api #126 | The user | What the action changed |
| `Disable`, `Enable` | A person is made inactive in a project, or active again (redix-api #126); `Take` when taking them out of it ends it | Their row of `InactiveMembers`, with the project | What the action changed |
| `Give`, `Take` | A permission in a project is ticked or unticked, «منح» and «سحب» (UC-008, UC-009; AssignProject and RemoveProject until 27 Dec 2026, findings row 625) | The `ProjectPermissions` row | The permission; every value of a removed row in `Before` |
| `RegisterProject` | A project is registered (UC-006, UC-066) | The project | Every value of the new record |
| `Create` | A unit is added (UC-006) | The unit | Every value of the new record |
| `CloseProject` | A project is closed (UC-006) | The project | Its status, old and new |
| `Update` | A project is renamed (UC-006), a unit is renamed (UC-006), an item's type changes (UC-012), or an account is edited (UC-015) | The project, the unit, the item, or the account | The values changed, old and new |
| `Delete` | A unit nothing used is deleted (BR-38) | The unit | Every value of the removed record in `Before` |

## How a use case records an action

Inside the write that makes its change, the endpoint records it with `changes.Change.Record`, which calls `history.Write` on the same transaction: the values are the ones the change set, and the change and its record are kept or lost together. Only the values the endpoint passes enter the History table, so a code never does.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A sign-in is recorded with the user and the time | `auth.Sessions.SignIn` | `SignInWithACodeSentToTheEmailTest.theCodeSentToTheEmailOpensASessionWithA15MinuteAccessToken`, `SignInWithACodeSentToTheEmailTest.aSignInIsInTheHistoryWithTheUserAndTheTime` |
| A sign-in by fingerprint or face is its own line (redix-api #190 R8) | `auth.Sessions.Renew` | `KeepAPhoneWithFingerprintOrFaceSignedInTest.turningBiometricsOnIsAnswered`, `KeepAPhoneWithFingerprintOrFaceSignedInTest.turningBiometricsOnAndOffIsInHistory`, `KeepAPhoneWithFingerprintOrFaceSignedInTest.aNewSignInStartsWithBiometricsOff` |
| A record is built from the values the save changes | `accounts.custodianFields`, and each domain's `fields` | `AddPeopleToAProjectAndTickTheirPermissionsTest.addingAPersonKeepsTheEmailTheManagerTyped`, `ManageUsersTest.aManagerAddsAPersonHoldingWhatWasTickedWhoSignsInWithACodeAndSeesTheProject`, `ReadTheHistoryTest.myHistoryIsMyOwnLoginsLinesAlone` |
| A database upgraded from before 27 Dec 2026 keeps every History line, each under the action's new name: AssignProject becomes Give and RemoveProject Take, every other column as it was (findings row 625, redix-api #232 R10) | migration `00098_give_and_take` | `SetUpTheEnvironmentAndBaseCodeTest.aDatabaseHoldingHistoryLinesUnderTheOldNamesUpgradedKeepsEveryLineUnderItsNewName` |
| No record can be changed or deleted, through the API or any query (AC-21.1) | The triggers `history_is_append_only_update` and `history_is_append_only_delete`, in the release 1 baseline (00074) | `KeepTheHistoryTest.noRecordOfTheTrailCanBeChangedOrDeletedByAnyone` |

## Read by

«سجل المشروع» reads a project's lines, one per request, each for whoever may see its record; «سجلي» reads the lines of one's own login (UC-069).
