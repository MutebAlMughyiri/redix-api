[Documentation](../README.md) › UC-010

# UC-010: Set the default project

**What it is for:** opening the usual project straight after sign-in (FR-37): a default project always opens directly (the owner, 8 Nov 2026).
**Who uses it:** anyone signed in, for themselves.
**Issue:** redix-api #28; the app side is redix-app #29. My name and mobile: redix-api #190 D12, R2.

## Endpoints

| Endpoint | Needs | Answers |
| --- | --- | --- |
| `POST /projects/{projectId}/default` | `ReadProject` in it | `200` `{ defaultProjectId }`; `403` without access |
| `DELETE /projects/default` | Any session | `200` `{ defaultProjectId: "" }` |

A session answers `defaultProjectId`, the project sign-in opens; empty when there is none or when access to it is gone, being made inactive in it included: the default is skipped, not cleared, and comes back when he is made active again (redix-api #126).

## Tables

| Table | Holds |
| --- | --- |
| `user_default_projects` | A user's default project, which sign-in opens, keyed by the user (findings row 216); no row means none |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A default project is kept for the next session, which opens it (AC-37.1) | `projects.Routes.setDefault`, `projects.DefaultOf` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| A default without access is not offered (AC-37.2) | `projects.DefaultOf` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| A default he is inactive in is skipped, not cleared, and comes back when he is active again (AC-37.2, redix-api #126) | `projects.DefaultOf`, `access.Book.Of` | `SetTheDefaultProjectTest.aDefaultProjectHeIsInactiveInIsSkippedNotClearedAndComesBackWhenHeIsActiveAgain` |
| A project without access cannot be the default (BR-33) | `access.ReadProject` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| A project waiting for approval cannot be the default | `access.ReadProject` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| A finished project can be the default | `access.ReadProject` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| A new default replaces the old, one row per user, the user being its key (findings row 216) | The key, `projects.Routes.setDefault` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| Removing the default leaves none, so sign-in shows the list | `projects.Routes.removeDefault` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |
| One user's default changes nothing for another | `projects.Routes.setDefault` | `SetTheDefaultProjectTest.aDefaultProjectIsKeptForTheNextSessionWhichOpensIt`, `SetTheDefaultProjectTest.aDefaultWithoutAccessIsNotOffered`, `SetTheDefaultProjectTest.aProjectWithoutAccessCannotBeTheDefault`, `SetTheDefaultProjectTest.aWaitingProjectCannotBeTheDefault`, `SetTheDefaultProjectTest.removingTheDefaultLeavesNoneSoSignInShowsTheList` |

## My email, name and mobile in Settings

Settings › «بريدي» changes the signed-in person's own email (redix-api #127, AC-56.1, R3), and «اسمي وجوالي» their name and mobile (redix-api #190 R2, D12): a person with no name goes by their email until they type one, and may sign in by the mobile once it is kept. The routes need a session.

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `POST /me/email` with `{ email }` | Sends a code of four digits to the new address, in the language of `Accept-Language`, every time it is asked (UC-002); the email stays as it was | `202`; `400` `emailInvalid`; `409` `emailTaken` |
| `POST /me/email/confirm` with `{ email, code }` | Makes the address the code went to the person's email, proven: every notice the person chose is mailed to it (UC-077 R4) | `204`; `400` `codeWrong` or `emailInvalid`; `409` `emailTaken` |
| `PUT /me` with `{ displayName, mobile }` | Keeps the person's own name and mobile, each empty for none | `204`; `400` `invalidName` or `invalidMobile`; `409` `mobileTaken` |

A session answers `email`, `displayName` and `mobile`, which Settings shows. The codes are kept in `email_codes` (UC-002). The code goes out as the template the instance's setting `Email__Templates__Confirm__ar` or `Email__Templates__Confirm__en` names, `confirm-ar` and `confirm-en` at Resend, as UC-002's mail does (redix-api #191).

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A new address holds only once its code is entered, and the old one until then; the change is in the History table, with the old and the new (AC-56.1, UC-005) | `auth.Codes.askToConfirm`, `auth.Codes.ConfirmEmail`, the `email_codes` table | `SetTheDefaultProjectTest.aNewAddressHoldsOnlyOnceItsCodeIsEnteredAndTheOldOneUntilThen`, `SetTheDefaultProjectTest.aWrongCodeLeavesTheOldAddress`, `SetTheDefaultProjectTest.aCodeConfirmsOnlyTheAddressItWasSentTo`, `SetTheDefaultProjectTest.aConfirmedAddressIsInTheHistoryByThePersonWithTheOldAndTheNew` |
| A new address signs its person out of every other device; the one that typed the code stays signed in (findings row 440, the owner, 5 Dec 2026) | `users.ChangeEmail`, `RevokeOtherDevices` | `SetTheDefaultProjectTest.aConfirmedAddressSignsItsPersonOutOfEveryOtherDevice` |
| The new address is well formed and no other account holds it, when asked and when confirmed (R9) | `users.RefusalOfEmail` | `SetTheDefaultProjectTest.anAddressAnotherAccountHoldsOrOneNotWellFormedIsRefusedAndNothingIsSent`, `SetTheDefaultProjectTest.anAddressAnotherAccountTookBeforeItsCodeWasEnteredIsRefused` |
| The code is the template of the language the phone asked in (AC-02.10, redix-api #191) | `auth.Codes.MailToConfirm` | `SetTheDefaultProjectTest.theConfirmationIsInTheLanguageThePhoneAskedIn`, `SetTheDefaultProjectTest.aConfirmationAskedInALanguageRedixDoesNotSpeakIsInArabic` (#191 R8) |
| A person keeps their own name and mobile, a mobile another account holds refused (redix-api #190 R2, R17, D12) | `users.EditMine` | `SetTheDefaultProjectTest.aPersonKeepsTheirOwnNameAndMobileAndAMobileAnotherAccountHoldsIsRefused`, `AddPeopleToAProjectAndTickTheirPermissionsTest.aPersonWithNoNameTypedGoesByTheirEmailUntilTheyTypeOne` |

## On the web: My email, My name and mobile (redix-api #175, #190)

Settings shows the email the person's account holds, and My email asks for a new one in the details panel, as the app's two dialogs do: the new email and Send code, through `auth.Codes.AskToConfirmEmail`, the rule `POST /me/email` runs, the app's asks and the web's counted together; then the code sent to it and Save, through `auth.Codes.ConfirmEmail`, the rule `POST /me/email/confirm` runs. Kept, the panel closes and Settings shows the new email; refused, the form says why in the app's words: an email the rules refuse, one another account holds, or a code that is wrong or expired. My name and mobile keeps both through `users.EditMine`, the rule `PUT /me` runs. Its pages are in `go-backend/web` (`myemail.go`, `myemail.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /details/my-email` | My email's first step | `200` the form |
| `POST /my-email` | Sends a code to the `email` typed | `200` the code's step, or the form saying why not |
| `POST /my-email/confirm` | Keeps the `email` the `code` was sent to | `200` the panel closed, Settings beside it; or the code's refusal line alone saying why not, the rest of the step standing (`HX-Retarget`) |
| `GET /details/my-details`, `POST /my-details` | My name and mobile; keeps `name` and `mobile` | `200` the form; then the panel closed, Settings beside it; or the form saying why not |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| My email sends a code to the new email and keeps it once the code comes back; an email another account holds, or a wrong code, is refused (AC-56.1) | `auth.Codes.AskToConfirmEmail`, `auth.Codes.ConfirmEmail` | `redixweb.SettingsTest.myEmailAsksForTheCodeSentToTheNewEmailAndAWrongCodeIsRefusedWithTheAppsWords` |
| My email's code counts down the 2 minutes it may be typed, as sign-in's does, from the same line; once they are out it says the code has expired, as a refusal, and Save is gray. A wrong code swaps only the refusal line, so the count runs on (redix-api findings row 508) | `web.codeTimer`, `web.countCodeDown`, `web.formMessage` | `redixweb.SettingsTest.myEmailsCodeCountsItsTwoMinutesDownThenSaysTheCodeHasExpiredAndGraysSave` |
| My name and mobile are kept from Settings, in the app's words when refused (redix-api #190 R2, D12) | `users.EditMine` | `redixweb.SettingsTest.myNameAndMobileAreKeptShownAtOnceInMyAccount` |
