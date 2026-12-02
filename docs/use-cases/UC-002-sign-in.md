[Documentation](../README.md) › UC-002

# UC-002: Sign in with username and password

**What it is for:** opening a session, so the app can act for a user; renewing it while the user keeps working; and, with «نسيت كلمة المرور؟», resetting a forgotten password with a code sent by email (redix-api #127).
**Who uses it:** every user with an account. The first user, the admin (BR-29), is created from configuration.
**Issue:** redix-api #21; the app side is redix-app #23. The forgotten password: redix-api #127.

## Endpoints

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `POST /auth/sign-in` | Checks a username or an email, and a password, and opens a session on a new device (redix-api #91) | `200` a session; `401` with `code` `invalidCredentials` or `accountLocked` |
| `POST /auth/refresh` | Renews a session with the device's refresh token, which it replaces | `200` a session; `401` with `code` `sessionExpired` |
| `POST /auth/forgot-password` | `{ login }`, a username or an email: sends a six-digit code to the account's email, in the language of `Accept-Language`, once the answer has left (redix-api #127, R5) | `202` at once whatever was typed, an unknown account and one with no email included; `429` asked too often |
| `GET /auth/google/start` | `?app=&challenge=&language=`, opened by the app in the phone's browser: the app's id, the S256 challenge of a verifier only the app holds, and its language; on to Google's page (redix-api #188) | `303` to Google; `400` for an app that is not REDIX or no S256 challenge; `404` where the instance offers no Google sign-in |
| `GET /auth/google/callback` | Google's return for the app: a page that sends the browser on to the app's own link, `<app id>:/google-signed-in?user=&code=` or `?refusal=` | `200` the page |
| `POST /auth/google/finish` | `{ userId, code, verifier }`: trades the code the page handed the app for a session | `200` a session; `401` with `code` `googleFailed` or `accountLocked` |
| `POST /auth/reset-with-code` | `{ login, code, newPassword }`: replaces the password once the code is right, and signs the person out everywhere | `204`; `400` `codeWrong` or `weakPassword` |

The two routes of a forgotten password are open without a session too, and share one limit per caller, `REDIX_EmailCodes__PermitsPerHour` (5 by default, as registration's); `/auth/forgot-password` is limited per login typed too, `auth.asksPerLoginAnHour` (5 an hour), whatever its case and whether or not it names an account (D4). A session is a JWT access token valid 15 minutes, the moment it expires (`accessTokenExpiresAt`, UTC, which the app renews before, redix-api #126), a refresh token, and whether the password must be changed first. Both endpoints are open without a session. Full requests and responses are in Swagger.

## Tables

| Table | Holds |
| --- | --- |
| `Users` | Username (unique), password hash, must-change-password, wrong passwords in a row, locked until |
| `devices` | One row per sign-in: the user, the SHA-256 of its refresh token (unique), when it expires, revoked, last seen |
| `EmailCodes` | The code sent for a person and a purpose, the last one: the address, the code's hash, when it stops working, its wrong tries, when it was spent (redix-api #127); also the code Google's return hands the app, purpose GoogleSignIn, its hash bound to the app's PKCE challenge, 2 minutes (#188 D4) |

## Rules and where they live

Each test named without `Test` is .NET's, replayed against Go as `TestReplayDotNetsAnswers/<Class>.<name>`; one named `Test…` is Go's own.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A password is stored only as its hash (NFR-09) | `credentials.Hash`, in ASP.NET Core Identity's format (PBKDF2, HMAC-SHA512, 100,000 iterations), so .NET's hashes still check | `AuthTests.TheRightPasswordOpensASessionWithA15MinuteAccessToken` |
| The right password opens a session with a 15-minute access token (FR-01, AC-01.1) | `auth.Sessions.SignIn`, `AccessTokens` | `AuthTests.TheRightPasswordOpensASessionWithA15MinuteAccessToken` |
| A person signs in with their Google account: Google's page opens in the browser, so a phone needs no Google services, and REDIX's server trades Google's code for the email itself, with its secret and a PKCE verifier, for the state it began with (redix-api #188 R1, R2, R3, R5) | `auth.Google.Begin`, `auth.Google.Return`, `web.GoogleForTheApp`, the web's `googleStart` and `googleCallback` | `TestR188_R1_AGoogleAccountSignsInTheAccountHoldingItsEmail`, `TestR188_R5_TheServerAsksGoogleForTheEmailOnlyForItsOwnState`, `TestR188_R5_GoogleRefusingTheTradeOpensNothing`, `TestWeb_R188_AGoogleAccountSignsInOnTheWeb` |
| Google's email opens only the account holding it, in any case of its letters, never a username; none holds it answers `googleNoAccount` and makes no account; an email Google has not verified opens nothing (#188 R4) | `auth.Sessions.GoogleAccount`, `auth.Google.emailOf` | `TestR188_R4_NoAccountHoldsTheEmailOrGoogleHasNotVerifiedIt` |
| A Google sign-in holds to the lock and writes SignIn, as a password one does (#188 R6) | `auth.Sessions.SignInByGoogle`, `auth.Sessions.open`, `auth.attempt` | `TestR188_R6_ALockedAccountStaysLocked` |
| The app's code opens a session once, within 2 minutes, and only with the verifier whose challenge the app began with, so a code another app caught from the link opens nothing (#188 R8) | `auth.Codes.HandOff`, `auth.Codes.TakeHandOff`; a return to a browser that began no sign-in has no link (`web.handOff`, D9) | `TestR188_R8_TheHandOffCodeOpensOnceAndOnlyForTheAppThatBegan`, `TestR188_D9_AReturnNoSignInBeganHasNowhereToGo` |
| Only an instance whose settings name its Google client offers it: `GET /config` answers `googleSignIn`, and the steps answer `404` elsewhere (#188 R7) | `auth.Google.Ready`, `server.fixedLimits` | `TestR188_R7_OnlyAnInstanceSetUpForGoogleOffersIt` |
| A wrong password and an unknown username get the same answer (AC-01.2) | `auth.Sessions.SignIn`, `auth.attempt` | `AuthTests.AWrongPasswordAndAnUnknownUsernameGetTheSameAnswer` |
| A person signs in with their username or their email, in any case of its letters, with their password; the app and the web through the one rule (redix-api #91 R1, R3, R7) | `auth.accountOf`, which a forgotten password shares, `auth.Sessions.SignIn` | `TestR91_R1_APersonSignsInWithTheirEmailInAnyCase`, `TestWeb_R91_APersonSignsInWithTheirEmail` |
| An email no account holds answers as an unknown username does, and wrong passwords typed with the email count toward the account's lock (redix-api #91 R5) | `auth.Sessions.SignIn`, `auth.attempt` | `TestR91_R5_AWrongEmailAnswersAsAWrongUsernameAndCountsTowardTheLock` |
| Five wrong passwords in a row lock the account for 15 minutes (AC-01.2) | `auth.attempt` | `AuthTests.FiveWrongPasswordsInARowLockTheAccountFor15Minutes` |
| The right password clears the count of wrong ones | `auth.attempt` | `AuthTests.TheRightPasswordClearsTheCountOfWrongOnes` |
| Someone inactive in every project signs in and renews as anyone does, to his project list, and a wrong password says what it says to anyone (redix-api #126, D3, R10) | `auth.attempt`, `auth.Sessions.Renew` | `AuthTests.R126_D3_SomeoneInactiveInEveryProjectSignsInAndRenewsAsAnyoneDoes`, `R126_R10_SomeoneInactiveInEveryProjectIsToldAWrongPasswordAsAnyoneIs` |
| An access token works for 15 minutes, by the server's clock | `credentials.Tokens.Check` | `AuthTests.AnAccessTokenWorksFor15MinutesByTheServersClock` |
| A session says when its access token expires, at sign-in and at each renewal, and the token is refused from then on (redix-api #126, R6) | `credentials.Tokens.Create`, `auth.Sessions.answer` | `AuthTests.R126_R6_ASessionSaysWhenItsAccessTokenExpiresAtSignInAndAtEachRenewal`, `R126_R6_AnAccessTokenIsRefusedOnceTheMomentItsSessionNamedHasPassed` |
| A refresh replaces the refresh token; the old one stops working | `auth.renew` | `AuthTests.ARefreshReplacesTheRefreshToken` |
| A refresh token unused for 12 hours expires (NFR-09) | `auth.canRefresh` | `AuthTests.ASessionUsedWithin12HoursStaysOpenAndOneUnusedFor12HoursEnds` |
| The session timeout is each instance's config file's `REDIX_Sessions__IdleTimeout`, a Go duration such as `12h` or `30m`, 12 hours unless set; a value that is no duration above zero stops the API from starting (NFR-09) | `environment.Read`, `auth.renew` | `TestNFR09_TheSessionTimeoutIsTheConfigFilesAndRefusesWhatIsNoDuration`, `TestNFR09_ARefreshTokenLastsTheSessionTimeoutTheConfigFileNames` |
| The wrong passwords that lock an account (5), how long it stays locked (15 minutes) and the shortest password (8) are each instance's config file's - `REDIX_SignIn__WrongPasswordsBeforeLock`, `REDIX_SignIn__LockDuration`, `REDIX_Passwords__MinimumLength` - and a value that is no number above zero stops the API from starting (AC-01.2, NFR-09; the owner, 24 Nov 2026, #97 D1) | `environment.SignIn`, `auth.attempt`, `users.KeepsPolicy` | `TestR97_TheSignInPolicyIsTheConfigFilesAndRefusesWhatIsNoValue`, `TestR97_AnAccountLocksAfterTheWrongPasswordsTheConfigFileNamesForAsLongAsItNames`, `TestR97_APasswordKeepsTheShortestLengthTheConfigFileNames` |
| Only the refresh token's hash is stored | `auth.hashOf` | Enforced by the model |
| The first user is the admin, from configuration, and must change the password (BR-29) | `auth.SeedAdmin`, as the server starts | `AuthTests.TheFirstUserIsTheAdminFromConfigurationAndMustChangeThePassword` |
| The seed waits while a migration is still to apply, so a rollback to before the `Users` table succeeds quietly | `auth.SeedAdmin` | `AdminSeedTests.AMigrationThatStopsBeforeTheUsersTableSeedsNothingAndSucceeds_AsARollbackDoes` |
| A sign-in is in the History table with the user and the time (UC-005) | `auth.Sessions.SignIn` | `AuthTests.ASignInIsInTheHistoryWithTheUserAndTheTime` |
| Every session says what its user holds everywhere (UC-009) | `auth.Sessions.answer` | `AuthTests.ASessionSaysWhatItsUserHoldsEverywhere` |
| «نسيت كلمة المرور؟» with a username or an email sends a six-digit code to the account's email; the code and a new password reset it (AC-02.6, D5) | `auth.Codes.SendResetCode`, `auth.Codes.ResetWithCode`, `auth.Codes.make` | `PasswordResetTests.AC_02_6_ACodeToTheAccountsEmailAndANewPasswordResetItAndTheOldOneNoLongerSignsIn`, `AC_02_6_D5_TheEmailNamesTheAccountAsTheUsernameDoesWhateverItsCase`, `AC_02_6_AWrongCodeResetsNothing` |
| The admin resets the same way, with the email set in Settings (R10, D6) | `auth.Codes.SendResetCode`, `auth.Codes.ResetWithCode` | `PasswordResetTests.R10_D6_TheAdminResetsTheSameWay` |
| Asking answers the same whether or not the account or its email exists, and sends nothing then (AC-02.7, R5) | `auth.Codes.SendResetCode`, `auth.Codes.ResetWithCode` | `PasswordResetTests.AC_02_7_R5_AnUnknownAccountOrOneWithNoEmailGetsTheSameAnswerAsAKnownOneAndNothingIsSent`, `EmailSenderTests.R5_D2_AnAzureSenderNotSetUpThrowsNothingSoTheAnswerStaysAsItWas` |
| The answer leaves before the code is made and sent, so how long it takes says nothing of the account (AC-02.7, R5) | `auth.Codes.forgotPassword`: it answers 202 and flushes it before it makes and sends the code | `PasswordResetTests.AC_02_7_R5_TheAnswerLeavesBeforeTheCodeIsSentSoHowLongItTakesSaysNothing` |
| A code works once, within 15 minutes, for 5 tries, and a new code ends the earlier one (AC-02.8, D3) | `auth.Codes.check`, `auth.Codes.make`, the `SpendCode` query | `PasswordResetTests.AC_02_8_ACodeWorksOnce`, `AC_02_8_ACodeWorksWithin15MinutesAndNotAfter`, `AC_02_8_FiveWrongCodesEndItSoTheRightOneIsRefusedAfterThemButNotWithATryLeft`, `AC_02_8_D3_ANewCodeEndsTheEarlierOne` |
| A code serves once even when requests carry it at the same moment: spending it marks only an unspent code, and a request that finds it spent answers as a wrong code; a reset code, an email's and Google's hand-off alike (findings row 426) | `auth.spend`, the `SpendCode` query | `TestRow426_AnEmailedCodeServesOnceEvenWhenRequestsCarryItAtOnce`, `TestRow426_AHandOffCodeOpensOnceEvenWhenRequestsCarryItAtOnce` |
| Asking too often is refused for a while, per caller (AC-02.8, D4) | `limits.PerHour`, `Window.PerAddress` | `PasswordResetTests.AC_02_8_D4_AskingTooOftenIsRefusedForAWhileAndAskingWithinTheLimitIsNot` |
| One login typed too often is refused for a while, whatever its case, an unknown one as an account's, and the refused ask sends nothing; another login is not (AC-02.8, D4, R5) | `auth.Codes.MayAskReset`, `limits.PerHour`, a window keyed by the login | `PasswordResetTests.AC_02_8_D4_OneLoginTypedTooOftenIsRefusedWhateverItsCaseAndAnotherLoginIsNot`, `AC_02_8_D4_R5_AnAccountsLoginIsLimitedAsAnUnknownOneIsAndTheRefusedAskSendsNothing` |
| Only the code's hash is kept (the rule) | `auth.Codes.make`, `credentials.Hash` | `PasswordResetTests.R127_OnlyTheCodesHashIsKept` |
| A reset ends every session, unlocks the account and asks for no other change; a wrong code ends nothing (AC-02.9, R7) | `users.ResetPassword`, the one reset a manager's uses too | `PasswordResetTests.AC_02_9_R7_AResetEndsEverySessionUnlocksTheAccountAndAsksForNoOtherChange`, `AC_02_9_AWrongCodeEndsNoSession` |
| A new password holds `PasswordPolicy`, and a refused one leaves the code unspent | `auth.Codes.ResetWithCode` | `PasswordResetTests.AWeakNewPasswordIsRefusedAndTheCodeStaysUnspent` |
| The email is in the language the phone asked in, Arabic for any other (AC-02.10, R8) | `web.Language`, `email.Send` | `PasswordResetTests.AC_02_10_R8_TheEmailIsInTheLanguageThePhoneAskedInAndArabicForAnyOther`, `EmailSenderTests.R8_AC_02_10_AnEmailsSubjectAndBodyAreTheTranslationsWordsInTheLanguageAskedWithItsCode` |
| Development keeps each email in a folder and sends nothing (D7) | `FolderEmailSender` | `EmailSenderTests.R127_D7_DevelopmentKeepsEachEmailAsAFileInItsFolderAndSendsNothing` |
| A reset by code is in the History table, by the person, never the password's hash (UC-005) | `auth.Codes.ResetWithCode` | `PasswordResetTests.AResetIsInTheHistoryByThePersonWithNoPasswordHash` |

## On the web (redix-api #161)

The web signs a person in through the same rules, `auth.Sessions.SignIn`, `Renew`, `ReplacePassword` and `SignOut`, and resets a forgotten password through `auth.Codes.MayAskReset`, `SendResetCode` and `ResetWithCode`, with the same limits, inside the shell every web page lives in ([the web's design](../web/DESIGN.md)). Its pages are in `go-backend/web`, on the web's own port.

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /` | The shell, signed in, or with the sign-in form in its content area | `200` the page |
| `GET /sign-in` | The sign-in form again, from Forgot password's Cancel | `200` the form |
| `POST /sign-in` | Signs in from the form: `username`, `password` | `200` the whole shell, its parts arriving; `422` the form with the refusal's words |
| `GET /forgot-password` | The Forgot password form, in the sign-in's place | `200` the form |
| `POST /forgot-password` | Asks for a reset code: `login`, a username or an email; `sent` once a code was sent | `200` the form with the code's fields, whatever the login names, the code emailed once the answer has left; `422` asked too often |
| `POST /reset-with-code` | Sets a new password: `login`, `code`, `new`, `confirm` | `200` the sign-in form, saying the password was changed; `422` the form with the refusal's words |
| `POST /change-password` | Replaces a temporary password: `current`, `new`, `confirm` | `200` the whole shell; `422` the form with the refusal's words |
| `POST /sign-out` | Ends this browser's session | `200` the shell with the sign-in form |
| `GET /tab/{name}`, `DELETE /tab/{name}` | Opens or closes a tab: its content, beside the tabs and the side menu | `200`; `404` for an item no feature has built |
| `POST /view` | Keeps the View menu's choices: `top`, `status`, `side`, `width` | `204` |
| `GET /language/{language}` | Keeps `ar` or `en` and opens the page again in it | `303` to `/`; `404` for any other |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The right password opens the shell, its parts arriving once; a wrong or locked one answers the app's words under the form | `web.site.signIn`, `auth.Sessions.SignIn` | `TestWeb_R1_TheRightPasswordOpensTheShellWithItsMotion`, `TestWeb_R1_AWrongPasswordAnswersTheFormWithTheAppsWords`, `TestWeb_R1_TheFifthWrongPasswordLocksAsOnThePhone` |
| The session lives in two cookies a page's script cannot read, sent to this site alone; a form another site posts is refused | `web.site.keep`, `http.CrossOriginProtection` | `TestWeb_R17_TheSessionsCookiesAreHiddenFromScriptAndOtherSites` |
| An expired access token is renewed inside the request; on the web 10 minutes unused end the session, each request renewing it, its access token lasting at most half that (`REDIX_Sessions__WebIdleTimeout`; the owner, 25 Nov 2026), which the form says | `web.site.session`, `auth.Sessions.Renew`, `environment.SignIn.ForTheWeb` | `TestWeb_R16_AnExpiredAccessTokenIsRenewedInsideTheRequest`, `TestWeb_R16_TenMinutesUnusedEndTheSessionAndUseKeepsItOpen`, `TestR16_TheWebsSessionTimeoutIsItsOwnSettingAndTheWebTakesIt` |
| A temporary password is changed before anything else | `web.site.open`, `web.site.changePassword` | `TestWeb_R13_ATemporaryPasswordIsChangedBeforeAnythingElse` |
| Sign out ends this browser's device, and only it, and clears its cookies | `web.site.signOut`, `auth.Sessions.SignOut` | `TestWeb_R16_SignOutEndsThisBrowserAndClearsItsCookies` |
| The language is chosen at the sign-in form's foot and in Settings, never in the top bar | `web.site.chooseLanguage`, `web.languageChoice` | `TestWeb_R11_TheLanguageIsInSettingsNotTheTopBar`, `TestWeb_R12_R20_TheSignInFormCarriesTheLanguageAndEnglishReadsLeftToRight` |
| Every side-menu item opens its tab | `web.contents` | `TestWeb_R14_R15_EverySideMenuItemOpensItsTabOnceBuilt` |
| "Forgot your password?" opens its form in the sign-in's place, and Cancel goes back | `web.signInForm`, `web.site.forgotPassword`, `web.site.signInAgain` | `TestWeb_AC02_6_ForgotPasswordOpensFromTheSignInAndCancelGoesBack` |
| A username or an email and Send email a code; the code and a new password, typed twice, reset it, and the sign-in says so; a refusal answers the app's words (AC-02.6) | `web.site.sendResetCode`, `web.site.resetWithCode`, `auth.Codes.SendResetCode`, `auth.Codes.ResetWithCode` | `TestWeb_AC02_6_AForgottenPasswordIsResetWithTheEmailedCodeThenTheSignInSaysSo`, `TestWeb_AC02_6_AResetIsRefusedWithTheAppsWords` |
| Asking answers the same whatever the login names, and sends nothing for an unknown one (AC-02.7) | `web.site.sendResetCode`, `auth.Codes.SendResetCode` | `TestWeb_AC02_7_AnUnknownLoginIsAnsweredAsAKnownOneAndNothingIsSent` |
| One login asks five times an hour and one address only so often, the app's asks counted with the web's; a refusal keeps the code's fields (AC-02.8, D4) | `auth.Codes.MayAskReset`, `limits.Window.AllowsCaller` | `TestWeb_AC02_8_OneLoginAsksFiveTimesAnHourTheAppsAsksCountedWithTheWebs`, `TestWeb_R290_ForgotPasswordAndRegisterShareTheAppsPerAddressWindows` |

## Left to later use cases

The user's projects in the session (UC-010). The history row of each sign-in came with UC-005, and the forced password change with token checks on every request with UC-003.
