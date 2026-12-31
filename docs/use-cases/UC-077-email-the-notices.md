[Documentation](../README.md) › UC-077

# UC-077: Email the notices

**What it is for:** each person learns by email what the bell tells them, as they choose: the welcome to a project and an entry waiting for their decision unless they turn them off, and any other kind they turn on (redix-api #124).
**Who uses it:** everyone with an account; each chooses in Shared settings, or the web's settings menu. Receiving is not an action, so it needs no permission; the email is the person's own bell row, so it tells only what they may see (BR-31).
**Issue:** redix-api #124.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `GET /me/emails` | Any session | `200` `{ isProven, kinds: [{ kind, byEmail }] }`: every kind the bell tells, in the order the database numbers them, with the person's choice or its default; `isProven` whether a code or Google ever proved the address |
| `PUT /me/emails` with `{ kinds: [{ kind, byEmail }] }` | Any session | `204`, every kind not named kept as it was; `400` `unknownKind` for a kind that is not one |

## Rules

| Rule | Text | Enforced by | Proved by |
| --- | --- | --- | --- |
| R1 | An email is the bell's notification, mailed after the change that told it commits; a refused change tells nobody and mails nothing | `notifications.Courier` | `EmailTheNoticesTest.aRefusedChangeEmailsNothing`, `everyKindTheBellTellsCanBeEmailedTheWelcomeAndAnEntryWaitingUntilTurnedOff` |
| R2 | Each person chooses, kind by kind; the welcome and an entry waiting for a decision are on until turned off, a default kept until prod has its push keys (the owner, 28 Dec 2026, decisions), every other kind off until turned on; one History line per change | `Kind.EmailsByDefault`, `users.SetEmailChoices` | `eachPersonsEmailChoicesAreKeptAndAKindTurnedOffSendsNothing`, `everyKindTheBellTellsCanBeEmailedTheWelcomeAndAnEntryWaitingUntilTurnedOff`; `redixweb.EmailsTest.theEmailChoicesSetOnTheWebAreKept` |
| R3 | A person added to a project by New user is told «أُضفت إلى هذا المشروع» in the bell and on the phone, and emailed «أُضفت إلى هذا المشروع في REDIX…», which tells them how to sign in, `notifications.addedToProjectEmail` (the owner, 28 Dec 2026), by the welcome's own template (redix-api #219), even before their first sign-in; tapping it opens the project's Home | `users.Create`, `Courier`, `Kind.EmailWord` | `aPersonAddedToAProjectIsEmailedEvenBeforeTheyFirstSignIn`, `theWelcomeEmailTellsHowToSignInAndTheBellOnlyThatThePersonWasAdded`; `redixweb.EmailsTest.theWelcomeOpensTheProjectsHome`, `redixweb.NotificationsTest.theWelcomeSaysOnlyThatThePersonWasAdded` |
| R4 | Every other email goes only to an address its person signed in with, by a code or Google, or confirmed in My email; an address another person types, or changes to, is unproven until then | `Sessions.open`, `ConfirmEmail`, the `SetEmail` query, `Courier.wanted` | `anAddressNeverSignedInWithGetsTheWelcomeAlone` |
| R5 | The email carries the project's name, REDIX in its place for a rejected request to join, whose project stays hidden (the owner, 28 Dec 2026), the kind's words, an entry named by its number and never its amount (the owner, 28 Dec 2026), in the language its person last signed in with, and the web's link to the notification; nothing else, but the welcome (R7) | `Courier.deliver`, `titleOf`, `Kind.EmailTextIn` | `theEmailIsInTheLanguageThePersonLastSignedInWith`, `aPersonAddedToAProjectIsEmailedEvenBeforeTheyFirstSignIn`, `aRejectedRequestToJoinIsEmailedTitledRedix` |
| R7 | The welcome email goes out by its own template, `welcome-ar` or `welcome-en`, carrying the server's web address and each store's page, WEB, IPHONE, ANDROID and HUAWEI, with the App Store's and Google Play's badges inside; a store not set carries the web address, since a template cannot leave a badge out (redix-api #219 R10-R13, G1) | `Courier.welcomeLinks`, `email.StoreBadges` | `theWelcomeCarriesTheServersLinksAndTheStoresBadges` |
| R8 | A person whose Telegram is linked gets the welcome there too, in the language they last signed in with: the project's name, and the web's button and a button for each store the server sets; none for a store not set (redix-api #219 R2, R8, R13) | `Kind.ByTelegram`, `Courier.message`, `auth.Telegram.Message` | `WelcomeOnTelegramTest.aPersonWithALinkedTelegramGetsTheWelcomeThere`, `.theMessageIsInThePersonsLanguage`, `.aRefusedNewUserSendsNothing` |
| R9 | A person with no linked Telegram, or on an instance that does not hold the bot, gets the email alone: a bot cannot write first, and one instance at a time holds it (redix-api #219 R5, R7) | the `TelegramAfter` query, `auth.Telegram.Message` | `WelcomeOnTelegramTest.anInstanceWithoutTheBotSendsTheEmailAlone` |
| R10 | The email's link opens its notification on the web as a page of its own; signed out, the sign-in comes first, then opens it (redix-api #124 AC4) | `web/notifications.site.notificationLink`, `web/shell.notificationArrivedAt` | web `redixweb.EmailsTest.aNoticesEmailedLinkOpensItsNotificationAfterTheSignIn` |

A notification told while the server was down, or before it started, is not mailed later: the courier starts at the newest row, the bell is the record and the email a nudge (#124 G4). Resend refusing, its day of 100 passed say, is logged and not retried (G2). The PC's Dev has no Resend key: the folder sender keeps each email as a file, its template's variables one a line, which the tests read (G7).

## Stored

`users.language` (`ar` by default) is the language the person last signed in with; `users.email_is_proven` (0 by default) is 1 once a code to the address or Google signed them in, or they confirmed it in My email, and 0 again when their email changes. `email_choices` holds a row only where a person's choice differs from its kind's default (#124 D7), core side; the archive keeps it with the shared tables. The welcome is a bell row of kind 11, `AddedToProject`. The two templates at Resend are named by the settings `Email__Templates__Notice__ar` and `Email__Templates__Notice__en`, which hand them TITLE (the project), TEXT (the kind's words) and LINK.

## On the app and the web

Shared settings and the web's settings menu hold «البريد الإلكتروني», how many kinds are on under it, opening a switch for each kind named as the bell names it, and, while the address is unproven, why only the welcome reaches it.

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /details/emails` | Settings' «البريد الإلكتروني» in the details panel: each kind, ticked when it also reaches the person by email | `200` the panel |
| `POST /emails` | Keeps the kinds ticked, every other kind off, through `users.SetEmailChoices`, the rule `PUT /me/emails` runs | `200` the panel again, and the line under Settings' email beside it |
