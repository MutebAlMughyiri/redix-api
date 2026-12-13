[Documentation](../README.md) › UC-076

# UC-076: Tell the day's withdrawals

**What it is for:** catching an entry someone forgot, by telling each person of the day's withdrawals at the time they chose (redix-api #121).
**Who uses it:** everyone active in a project, on by default; each turns it off or chooses its time in Shared settings, or the web's settings menu. Receiving is not an action, so it needs no permission; what the person sees decides what counts (BR-31).
**Issue:** redix-api #121.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /me/daily-notice` | Any session | `200` `{ isOn, at }`, `at` HH:mm, the same for every project of the person |
| `PUT /me/daily-notice` with `{ isOn, at }` | Any session | `204`; `400` `invalidTime` for a time that is not HH:mm |
| `GET /projects/{projectId}/entries` and `GET /projects/{projectId}/entries/count` | `ReadProject` | read `enteredFrom` and `enteredTo` (yyyy-MM-dd) beside `from` and `to` |
| `GET /notifications` | Any session | each row's `day`, yyyy-MM-dd for a day's notice, empty for any other kind |

## Rules

| Rule | Text | Enforced by | Proved by |
| --- | --- | --- | --- |
| R1 | At the minute a person chose, in each project's zone, they are told of that project's day once | `entries.DayNotice` | `TellTheDaysWithdrawalsTest.theDaysWithdrawalsAreToldAtThePersonsTimeOncePerProject` |
| R2 | A notice belongs to the day of the minute before it: at midnight the day that ended, at any other time the day so far | `entries.DayNotice.tellAt` | The same test |
| R3 | It is told only when the list it opens holds an entry the person may see: of an expense kind (BR-07), entered that day, in any status but removed | `entries.Opens`, `entries.Counted` | `aDayWithNoWithdrawalsTheyMaySeeTellsNothing`, `theNoticeOpensTheEntriesEnteredThatDayAndCountsAsTheListDoes` |
| R4 | A person who turned it off is told nothing | the `DailyNoticesDue` query | `aPersonWhoTurnedTheNoticeOffIsToldNothing` |
| R5 | Tapping it opens Entries entered on its day, purchases and contractor payments | redix-app `NotificationsScreen`, `web.searchedBy` | Patrol `notifications/day_withdrawals_test.dart`; `redixweb.DailyNoticeTest.aDaysNoticeOpensEntriesEnteredThatDay` |
| R6 | The setting is the person's own: on or off and a time HH:mm, one History line per change; another time is refused `invalidTime` | `users.SetDailyNotice` | `theDailyNoticeSettingIsKeptPerPersonAndAnInvalidTimeIsRefused`; `redixweb.DailyNoticeTest.theDailyNoticeSetOnTheWebIsKept` |
| R7 | The Entries search keeps entries entered from `enteredFrom` to `enteredTo`, both days included, in the project's zone, beside their own date | `entries.searchOf` | `entriesAreFoundByTheDayTheyWereEnteredBesideTheirOwnDate` |

A minute the server was down is not told later: the bell is a nudge, and the list is always there (#121 G1). A person in projects of two zones is told in each at their minute in that zone (G2). A notice already told stays when its entries are removed; its list then shows what is left (G8).

## Stored

`users.daily_notice_is_on` (1 by default) and `users.daily_notice_minute` (0 to 1439, 0 by default: midnight) hold the setting, core side. A day's notice is a bell row of kind 11, `DayWithdrawals`; the day it is about is kept in `notification_days`, as `notification_entries` keeps the entry another kind is about. The archive keeps `notification_days` beside `notification_entries`.

## On the app and the web

Shared settings and the web's settings menu hold «تنبيه سحوبات اليوم», its time or «متوقف» under it, opening on and off and the time. The bell row says «سحوبات اليوم جاهزة لمراجعتك», naming no number or day, so push (#53) and email (#124) can carry it as it is. Tapping it opens Entries with «تاريخ الإدخال» on its day and the purchases and contractor payments chosen; «تاريخ الإدخال» is a second period in Entries' filters, beside the entry's own date.
