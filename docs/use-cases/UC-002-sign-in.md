[Documentation](../README.md) › UC-002

# UC-002: Sign in with a code sent to the email or Telegram

**What it is for:** opening a session, so the app can act for a user, with a code sent to their email, or to their mobile's Telegram where the instance has its bot (redix-api #215), or, the second way, with the Google account that holds it, for a day the mail is down (redix-api #190 R1, R20); and renewing it while they keep working.
**Who uses it:** everyone. An email no account holds gets an account as its code is typed, or as Google proves it (R19, R20). The first user, the admin (BR-29), is made from the email the settings name (D2).
**Issue:** redix-api #21, and #190 "Sign in by a code sent to the email, Google the second way: every account gets an email and a mobile first, then the password goes"; the app side is redix-app #23. The Google sign-in is #188; Telegram is #215 "Sign in by mobile with the code on Telegram, switched on in configuration, free only", whose WhatsApp half went on 13 Dec 2026 (findings row 556). The password, the username, the forgotten and the changed password (#91, #113, #127) went with #190 (R3).

## Endpoints

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `POST /auth/sign-in-code` | `{ login }`: an email, or a mobile an account holds; sends a code of four digits to the account's email, or to the email typed, or a mobile's to its Telegram where the instance has its bot (#215), in the language of `Accept-Language`, once the answer has left, every time it is asked (R6, R16) | `202` whoever the login names; `400` `invalidLogin` |
| `POST /auth/sign-in-code/finish` | `{ login, install, code }`: opens a session on a new device, for the account holding the address the code went to, made now for an email none holds (R19) | `200` a session; `400` `codeWrong` |
| `GET /auth/google/start` | `?app=&challenge=&language=`, opened by the app in the phone's browser: the app's id, the S256 challenge of a verifier only the app holds, and its language; on to Google's page (redix-api #188) | `303` to Google; `400` for an app that is not REDIX or no S256 challenge; `404` where the instance offers no Google sign-in |
| `GET /auth/google/callback` | Google's return for the app: a page that sends the browser on to the app's own link, `<app id>:/google-signed-in?code=`, or with no code when the sign-in did not finish | `200` the page |
| `POST /auth/google/finish` | `{ code, verifier, install }`: trades the code the page handed the app for a session on a new device (redix-api #188 R8) | `200` a session; `401` `googleFailed` |
| `POST /auth/refresh` | Renews a session with the device's refresh token, which it replaces; the token it replaced last renews too, for a reply that was lost or a second renewal at the same moment (findings row 688) | `200` a session; `401` `sessionExpired` |

All are open without a session. A session is a JWT access token valid 15 minutes, the moment it expires (`accessTokenExpiresAt`, UTC, which the app renews before, redix-api #126), a refresh token, and the user: their name, email and mobile. Full requests and responses are in Swagger.

## How every request is secured

| Step | Code |
| --- | --- |
| The access token is checked with the same key, issuer and audience it was signed with, and only between its start and its end, with no leeway | `credentials.Tokens.Check` |
| The token's device must still be open, so a revoked device is refused at the next request; someone inactive in a project keeps their session, and that project's routes refuse them (redix-api #126) | `access.Gate.Check` |
| Every route not open to all asks for a session | `access.Gate.SignedIn`, `access.Gate.Needs` |

## Tables

| Table | Holds |
| --- | --- |
| `users` | The person's email (unique), mobile (unique when there is one) and name |
| `devices` | One row per sign-in: the user, the SHA-256 of its refresh token (unique), when it expires, revoked, last seen, the install it was made on |
| `sent_codes` | Each code asked for in the last day: the address it went to, the code's hash, when it was asked, when it stops working, its tries, when it was spent |
| `google_codes` | The code Google's return handed the app, its hash bound to the app's PKCE challenge, the email Google proved, and when it stops working; gone as it is traded (redix-api #188 R8) |

## Sending and typing a code

Every ask makes a code and mails it, in every environment, however many came before: the rations of B1 to B5 and B7 are gone (the owner, 11 Dec 2026). A new code ends the one before.

| | The rule | Past it |
| --- | --- | --- |
| B6 | 5 tries of a code, in 2 minutes (the owner, 11 Dec 2026; 15 before) | `codeWrong` |

## The mail (redix-api #191)

Each sign-in keeps the language it asked in on the account, the language of the person's notices by email, and a sign-in by an emailed code or by Google proves the address, so every notice they chose reaches it; a sign-in by a mobile proves nothing about the email (UC-077 R4, R5).

A code goes out as one of the mail provider's templates, by the asker's language, Arabic for any other: the one the instance's setting `Email__Templates__SignIn__ar` or `Email__Templates__SignIn__en` names, `sign-in-ar` and `sign-in-en` at Resend, rows of its `config_values`, so a move to another provider changes only those rows (the owner, 11 Dec 2026). REDIX sends the template, the code and its logo, which goes inside the mail as an inline picture the template draws (`cid:redix-logo`), so it shows whatever server answers; the template owns the subject, the words and the look. The code stands alone, large and selectable, which a long press or a double click copies: a mail cannot put anything on the clipboard (the owner, 11 Dec 2026). With no `Email__ResendKey`, as on the owner's PC, the mail is a file in the folder naming its template and the code.

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The code sent to the email opens a session with a 15-minute access token, and the sign-in is in the History table with the user and the time (FR-01, AC-01.1, UC-005, R1) | `auth.Sessions.SignIn`, `credentials.Tokens.Create` | `SignInWithACodeSentToTheEmailTest.theCodeSentToTheEmailOpensASessionWithA15MinuteAccessToken`, `SignInWithACodeSentToTheEmailTest.aSignInIsInTheHistoryWithTheUserAndTheTime` |
| No other route signs anyone in: no password, no reset, no change of password (R1, R3) | `auth.MapCodes`, `auth.MapSessions`, `auth.MapGoogle` | `SignInWithACodeSentToTheEmailTest.noOtherRouteSignsAnyoneIn` |
| A code has four digits and works once, for 5 tries in 2 minutes (`auth.CodeLifetime`, the owner, 11 Dec 2026); a wrong one and an expired one answer the same (R6, R18, B6) | `auth.Codes.check`, `auth.spend` | `SignInWithACodeSentToTheEmailTest.aCodeOfFourDigitsWorksOnce`, `SignInWithACodeSentToTheEmailTest.aCodeWorksWithin2MinutesAndNotAfter`, `SignInWithACodeSentToTheEmailTest.aWrongCodeOpensNothing`, `SignInWithACodeSentToTheEmailTest.fiveWrongCodesEndItSoTheRightOneIsRefusedAfterThemButNotWithATryLeft` |
| A code serves once even when requests carry it at the same moment: spending it marks only an unspent code, and a request that finds it spent answers as a wrong code (findings row 426) | `auth.spend`, the `SpendCode` query | `SignInWithACodeSentToTheEmailTest.aCodeServesOnceEvenWhenRequestsCarryItAtTheSameMoment` |
| Asking never says whether an account holds the login: each is answered 202, before the code is mailed, so how long it takes says nothing either (R6) | `auth.Codes.askToSignIn`, `auth.Codes.Ask` | `SignInWithACodeSentToTheEmailTest.anUnknownEmailGetsTheSameAnswerAsAKnownOne`, `SignInWithACodeSentToTheEmailTest.theAnswerLeavesBeforeTheCodeIsSentSoHowLongItTakesSaysNothing` |
| Only an email or a mobile asks for a code (R16) | `auth.Codes.Ask`, `users.IsEmail`, `users.IsMobile` | `SignInWithACodeSentToTheEmailTest.onlyAnEmailOrAMobileAsksForACode` |
| A mobile signs in once its account keeps it, and its code goes to the account's email where the instance has no Telegram bot; one no account holds gets no code and makes no account (R16, R17, #215 R17) | `auth.accountOf`, `auth.holderOf` | `SignInWithACodeSentToTheEmailTest.aMobileSignsInOnceItsAccountKeepsItAndItsCodeGoesToTheEmail`, `SignInWithACodeSentToTheEmailTest.aMobileNoAccountHoldsGetsNoCodeAndMakesNoAccount` |
| An email no account holds becomes one as its code is typed, never before, holding no project (R19, D13) | `auth.holderOf`, `users.New` | `SignInWithACodeSentToTheEmailTest.anEmailNoAccountHoldsBecomesOneAsItsCodeIsTypedAndNeverBefore`, `SignInWithACodeSentToTheEmailTest.askingForACodeMakesNoAccountSoThePersonAddedByThatEmailLaterTakesTheNameTypedForThem` |
| Google's page opens in the browser, so a phone needs no Google services, and REDIX's server trades Google's code for the email itself, with its secret and a PKCE verifier, for the state it began with (redix-api #188 R1, R2, R3, R5) | `auth.Google.Begin`, `auth.Google.Return`, `web/shell.GoogleForTheApp`, the web's `googleStart` and `googleCallback` | `SignInWithACodeSentToTheEmailTest.googlesReturnThatNoStartBeganHasNowhereToGoAndOpensNothing` |
| Google's email opens the account holding it, in any case of its letters, or makes it, as a typed code does; an email Google has not verified opens nothing (#190 R20, #188 R4) | `auth.holderOf`, `auth.Google.emailOf` | - |
| The code handed to the app works once, for 2 minutes, and only for the app that began (#188 R8, findings row 426) | `auth.Sessions.HandOff`, `auth.Sessions.FinishHandOff`, the `TakeGoogleCode` query | `SignInWithACodeSentToTheEmailTest.aCodeTheAppWasNotHandedOpensNoSession` |
| A sign-in by Google is in the History table as `SignInByGoogle` (R8) | `auth.Sessions.open` | - |
| Only an instance whose settings name its Google client offers it: `GET /config` answers `googleSignIn`, and the steps answer `404` elsewhere (#188 R7) | `auth.Google.Ready`, `server.fixedLimits` | `SignInWithACodeSentToTheEmailTest.anInstanceSetUpForGoogleOffersItAndItsStartSendsTheBrowserToGoogle`, `SignInWithACodeSentToTheEmailTest.googlesStartRefusesAnAppThatIsNotRedixOrAChallengeThatIsNoS256One` |
| Every ask mails a new code, which ends the one before (the owner, 11 Dec 2026) | `auth.Codes.Ask`, the `LastCode` query | `SignInWithACodeSentToTheEmailTest.aNewCodeEndsTheEarlierOne` |
| Only a code's hash is kept, and a code older than a day is deleted (R6) | `auth.makeCode`, `auth.hashOf` | - |
| The email is the template of the language the phone asked in, Arabic for any other, as the instance's settings name it (AC-02.10, redix-api #191) | `web.Language`, `email.Kind.Template`, `auth.Codes.SendToSignIn` | `SignInWithACodeSentToTheEmailTest.theEmailIsInTheLanguageThePhoneAskedInAndArabicForAnyOther` |
| An email names its template and carries the code alone; the template owns its words (redix-api #191 R5) | `email.Resend`, `email.Folder` | `SignInWithACodeSentToTheEmailTest.anEmailNamesItsResendTemplateAndCarriesTheCodeAlone` |
| With no Resend key, each email is kept in a folder and none is sent (#127 D7, #191 D7) | `email.SenderOf`, `email.Folder` | `SignInWithACodeSentToTheEmailTest.developmentKeepsEachEmailAsAFileInItsFolderAndSendsNothing` |
| An access token works for 15 minutes, by the server's clock, and a session says when it expires (redix-api #126, R6) | `credentials.Tokens.Check`, `auth.Sessions.answer` | `SignInWithACodeSentToTheEmailTest.theCodeSentToTheEmailOpensASessionWithA15MinuteAccessToken`, `SignInWithACodeSentToTheEmailTest.anAccessTokenWorksFor15MinutesByTheServersClock`, `SignInWithACodeSentToTheEmailTest.anAccessTokenIsRefusedOnceTheMomentItsSessionNamedHasPassed` |
| A refresh replaces the refresh token, the old one stops working, and one unused for 12 hours expires (NFR-09) | `auth.renew`, `auth.canRefresh` | `SignInWithACodeSentToTheEmailTest.aRefreshReplacesTheRefreshTokenAndTheOneItReplacedIsRefusedOnceTheNewOneHasRenewed`, `SignInWithACodeSentToTheEmailTest.aSessionUsedWithin12HoursStaysOpenAndOneUnusedFor12HoursEnds` |
| The session timeout is each instance's `REDIX_Sessions__IdleTimeout`, a Go duration such as `12h` or `30m`, 12 hours unless set; a value that is no duration above zero stops the API from starting (NFR-09) | `environment.Read`, `auth.renew` | `SignInWithACodeSentToTheEmailTest.aSessionSaysWhenItsAccessTokenExpiresAtSignInAndAtEachRenewal`, `SetUpTheEnvironmentAndBaseCodeTest.aSessionLengthThatIsNoDurationAboveZeroStopsTheServerAtItsStartNamingItsVariable` |
| Every route not open to all answers `401` with no token, or one not valid | `access.Gate` | `PermissionsTest.noTokenIsAskedToSignInAndATokenThatIsNotValidIsNamedInTheChallenge`, `PermissionsTest.aSessionlessRequestIsUnauthorized` |
| A revoked device is refused at its next request | `access.Gate.Check` | `SignOutTest.aSignOutEndsThisDeviceOnly`, `KeepAPhoneWithFingerprintOrFaceSignedInTest.biometricsDoNotOutliveARevokedPhone` |
| The first user is the admin, made on an empty database from the email the settings name, who signs in as anyone does (BR-29, D2) | `auth.SeedAdmin`, as the server starts | `SignInWithACodeSentToTheEmailTest.theFirstUserIsTheAdminFromConfigurationWhoApprovesProjects` |
| Whoever lost their mailbox gets back in through whoever manages their users, who changes their email (R7) | `users.EditDetails` (UC-007) | `ManageUsersTest.theManagerChangesAPersonsEmailOrKeepsIt`, `ManageUsersTest.theManagerChangingAPersonsEmailSendsTheNextCodeThereAndTheOneBeforeOpensNothingOfTheirs`, `ManageUsersTest.theManagerCannotGiveAnEmailAnotherAccountHoldsNorOneNotWellFormed` |

## By Telegram (redix-api #215)

A mobile's code also goes where it is free, by an app that proved the person holds the number: REDIX's own Telegram bot (R1, R5, R14). It is on in an instance whose settings name it, as Google is, with `Telegram__Token` and `Telegram__Bot` (R3, D3); there is nothing to choose, and without it a mobile's code goes to its account's email as before (R4, R17). WhatsApp, built beside it, went on 13 Dec 2026 with its settings, routes and words, the owner finding Telegram enough (findings row 556).

- **Telegram:** the first time, the person opens REDIX's bot, taps Start, then Telegram's own Share my number; the bot links that chat to the account holding the number and answers with a sign-in code at once, so the person need not go back and ask for one (findings row 565). From then on, a mobile's asked code arrives there. The server reads the bot's messages by long polling, so it needs no open port, and one instance at a time holds the bot (D5, R20).

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `GET /auth/telegram` | On to the instance's bot, `t.me/<Telegram__Bot>` (D13) | `302`; `404` where Telegram is off |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Telegram is on where its settings are set, and `GET /config` says so as `telegramSignIn`; it names no WhatsApp (#215 R3, D3, findings row 556) | `auth.Telegram.Ready`, `auth.Codes.ByTelegram`, `server.fixedLimits` | `ChannelsTest.configSaysWhetherTelegramIsOnAndNamesNoWhatsApp` |
| A mobile's asked code goes to its account's Telegram chat where the instance has its bot, else to its account's email (#215 R1, R4, R17) | `auth.Codes.Ask` | `SignInByTelegramTest.aLinkedMobileGetsItsCodeInTelegramInTheLanguageItWasAskedIn`, `ChannelsTest.withoutTelegramAMobilesCodeGoesToItsAccountsEmail` |
| A mobile not linked yet is sent nothing, not even an email, and answers as any other does (#215 G1, R18) | `auth.Telegram.sendCode` | `SignInByTelegramTest.aMobileNotLinkedYetIsSentNothingNotEvenAnEmail`, `SignInByTelegramTest.anUnknownMobileGetsTheSameAnswerAsALinkedOne` |
| The bot links only a number its sender shares as their own, and answers it with a new sign-in code; someone else's contact, or a number no account holds, links nothing; it answers in the sender's Telegram language (#215 R14, D7, D9; findings row 565) | `auth.Telegram.replyTo`, the `LinkTelegram` query, `auth.makeCode` | `SignInByTelegramTest.theBotAsksForTheNumberWithTelegramsOwnButtonInTheSendersLanguage`, `SignInByTelegramTest.aNumberSharedThatIsNotTheSharersOwnLinksNothing`, `SignInByTelegramTest.aNumberNoAccountHoldsLinksNothing`, `SignInByTelegramTest.aNumberSharedIsAnsweredWithACodeThatSignsIn` |
| The bot's first answer says what the number and the chat are kept for, sign-in codes alone, and how to unlink; /stop unlinks the chat at once and asks for the number again, as Telegram's terms for bots ask consent to be informed and revocable (findings row 566) | `auth.Telegram.replyTo`, the `UnlinkTelegram` query | `SignInByTelegramTest.aChatThatSendsStopIsUnlinkedAndGetsNoMoreCodes`, `SignInByTelegramTest.theBotAsksForTheNumberWithTelegramsOwnButtonInTheSendersLanguage` |
| Changing a mobile ends its Telegram link; saving the same one keeps it (#215 R16) | the `SetDetails` query | `SignInByTelegramTest.changingTheMobileEndsTheTelegramLinkAndKeepingItKeepsTheLink` |
| A mobile is kept in its international form; `05XXXXXXXX` is `+9665XXXXXXXX`, any other form as typed (#215 R15, D12) | `users.MobileOf` | `SignInByTelegramTest.aLocalAndAnInternationalNumberAreOneMobile` |
| A Telegram code keeps the email code's rules: four digits, once, 5 tries in 2 minutes, a new one ends the one before (#215 R8) | `auth.makeCode`, `auth.Codes.check` | `SignInByTelegramTest.aTelegramCodeWorksOnceAndANewOneEndsTheOneBefore` |
| The bot's link answers `404` where Telegram is off; WhatsApp's link and Meta's webhook answer `404` everywhere, since it went (#215 D13, findings row 556) | `auth.Codes.toTelegram`; no route for WhatsApp | `ChannelsTest.withoutTelegramItsLinkIsNotFound`, `ChannelsTest.whatsAppsLinkAndMetasAddressAreNotFound`, `SignInByTelegramTest.theBotsLinkOpensRedixsBotInTelegram` |
| The bot's token never reaches a log (#215 R11) | `auth.Telegram.call` | - |

## On the web (redix-api #161, #190 R14)

The web signs a person in through the same rules, `auth.Codes.Ask`, `auth.Sessions.SignIn`, `Renew` and `SignOut`, inside the shell every web page lives in ([the web's design](../web/DESIGN.md)). A browser keeps an install id of its own in a cookie (D14). Its pages are in `go-backend/web`, on the web's own port.

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /` | The shell, signed in, or with the sign-in form in its content area; on a phone that has not chosen the web, the phone page in the sign-in's place (redix-api #176) | `200` the page |
| `GET /web-anyway` | Keeps a phone's choice of the web over the app for a year, in the `redix_phone` cookie (redix-api #176 R7) | `303` to `/` |
| `POST /sign-in` | Asks for a code: `login`, an email or a mobile | `200` the code's form, whatever the login names, which says the code went to Telegram for a mobile where the instance has its bot; `422` the refusal's words under the form |
| `POST /sign-in/code` | Signs in: `login`, `code` | `200` the whole shell, its parts arriving; `422` the refusal's words under the form |
| `POST /sign-in/back` | The sign-in form again, the `login` as typed | `200` the form |
| `GET /google/start` | On to Google's page, in the page's language (redix-api #188) | `303` to Google; `404` where the instance offers no Google sign-in |
| `GET /google/callback` | Google's return: signs in the account holding the email it proved, or makes it | `200` a page that sends the browser on to `/`; `200` the sign-in form saying it did not finish |
| `POST /sign-out` | Ends this browser's session | `200` the shell with the sign-in form |
| `GET /tab/{name}`, `DELETE /tab/{name}` | Opens or closes a tab: its content, beside the tabs and the side menu | `200`; `404` for an item no feature has built; with no session the sign-in form, whatever it names, as the shell's `Map` (`web/shell/site.go`) wraps it in `s.viewing` (the owner, 31 Dec 2026, findings row 750) |
| `POST /view` | Keeps the View menu's choices: `top`, `status`, `side`, `width` | `204` |
| `GET /language/{language}` | Keeps `ar` or `en` and opens the page again in it | `303` to `/`; `404` for any other |
| `GET /theme/{theme}` | Keeps Settings' appearance, `system`, `light` or `dark`, and opens the page again in it (#175 D1) | `303` to `/`; `404` for any other |
| `POST /columns/{list}` | Keeps the columns a list's «الأعمدة» menu left shown, in their cookie, and draws the tab in front again with them | `200` the tab; `404` for a list with no choice of columns; with no session the sign-in form, whatever it names (findings row 750) |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The right code opens the shell, its parts arriving once; a refusal answers the app's words under the form | `web/shell.Site.askForCode`, `web/shell.Site.signIn` | `redixweb.SignInWithACodeSentToTheEmailTest.theRightCodeOpensTheShellItsPartsArriving`, `redixweb.SignInWithACodeSentToTheEmailTest.aWrongCodeIsRefusedWithTheAppsWords`, `redixweb.SignInWithACodeSentToTheEmailTest.backFromTheCodeKeepsTheEmailTyped`, `redixweb.SignInWithACodeSentToTheEmailTest.whatIsNeitherAnEmailNorAMobileIsRefusedWithTheAppsWords` |
| One line under Send code, for everyone, says signing in agrees to the terms of use and the privacy policy, each name a link to its page in a tab of its own, as on the app (findings row 441, the owner, 5 Dec 2026; the word `signIn.agreement`, the release 1 baseline (00074)) | `web/shell.signInAgreement`, `web/shell.agreementParts` | `redixweb.SignInWithACodeSentToTheEmailTest.oneLineUnderSendCodeSaysSigningInAgreesToTheTermsAndThePrivacyPolicyEachALinkToItsPageInATabOfItsOwn` |
| Google signs in under the code's button, only where the instance is set up for it (R20, #188 R7) | `web/shell.signInForm`, `web/shell.Site.googleCallback` | `redixweb.SignInWithACodeSentToTheEmailTest.theSignInOffersGoogleUnderOrWhereTheInstanceIsSetUpForIt`, `redixweb.SignInWithACodeSentToTheEmailTest.aReturnFromGoogleTheBrowserDidNotBeginSaysItDidNotFinish`, `redixweb.SignInWithACodeSentToTheEmailTest.aGoogleAccountOpensTheShellForTheAccountHoldingItsEmail` |
| The code's form counts down the 2 minutes its code may be typed, «تنتهي صلاحية الرمز بعد 1:59»; once they are out it says «انتهت صلاحية الرمز. أرسل رمزًا آخر.» as a refusal and Sign in is gray until another code's form takes its place, as the app's code screen does (the owner, 11 Dec 2026; the words `signIn.codeExpiresIn`, `signIn.codeExpired`, the release 1 baseline (00074)) | `web/shell.codeForm`, `web/shell.CodeTimer`, `web/shell.CountCodeDown` | `redixweb.SignInWithACodeSentToTheEmailTest.theCodeFormCountsItsTwoMinutesDownThenSaysTheCodeHasExpiredAndGraysSignIn` |
| A mobile signs in, and another code may be asked for at once (R16; the owner, 11 Dec 2026) | `web/shell.Site.askForCode` | `redixweb.SignInWithACodeSentToTheEmailTest.aMobileSignsInItsCodeSentToTheEmailOfItsAccount` |
| A newcomer signs in to an empty list of projects, with Register new project (R15, R19) | `auth.Sessions.SignIn` | `redixweb.SignInWithACodeSentToTheEmailTest.anEmailNobodyHasBecomesAnAccountWhenItsCodeIsTyped` |
| The sign-in form asks for an email or a mobile alone, the cursor waiting in it, then in the code's field, which takes four digits | `web/shell.signInForm`, `web/shell.codeForm` | `redixweb.SignInWithACodeSentToTheEmailTest.theSignInFormAsksForAnEmailOrAMobileAndNothingElse`, `redixweb.SignInWithACodeSentToTheEmailTest.theEmailTakesTheFocusThenTheCodeAndEnterDoesEachStep`, `redixweb.SignInWithACodeSentToTheEmailTest.theSignInCodeTakesFourDigitsAndNothingElse` |
| The session lives in two cookies a page's script cannot read, sent to this site alone; a form another site posts is refused | `web/shell.Site.keep`, `http.CrossOriginProtection` | `redixweb.SignInWithACodeSentToTheEmailTest.theSessionsCookiesCannotBeReadByThePagesScriptAndGoWithALinkOpenedFromMail` |
| An expired access token is renewed inside the request; on the web 12 hours unused end the session, each request renewing it (`REDIX_Sessions__WebIdleTimeout`, Q1), which the form says | `web/shell.Site.session`, `auth.Sessions.Renew` | - |
| Findings row 688: a renewal with the token the device replaced last renews as one with the current token, so two renewals at once or a lost reply never sign the person out; each renewal runs in one transaction | `auth.Sessions.Renew`, `auth.renew`, migration `00106_previous_refresh_token` | `SignInWithACodeSentToTheEmailTest.aRenewalWhoseAnswerWasLostRenewsAgainWithTheTokenItSent`, `SignInWithACodeSentToTheEmailTest.aRefreshReplacesTheRefreshTokenAndTheOneItReplacedIsRefusedOnceTheNewOneHasRenewed` |
| Sign out ends this browser's device, and only it, and clears its cookies | `web/shell.Site.signOut`, `auth.Sessions.SignOut` | `redixweb.SignOutTest.signOutReturnsToTheSignInFormAndAReloadStaysSignedOut` |
| The language is chosen at the sign-in form's foot and in Settings, never in the top bar | `web/shell.Site.chooseLanguage`, `web/shell.languageChoice` | `redixweb.WorkInTheShellTest.theLanguageIsChosenInSettingsNotInTheTopBar`, `redixweb.SignInWithACodeSentToTheEmailTest.theLanguageIsChosenAtTheSignInFormsFoot` |
| The sign-in names the App Store, Google Play and AppGallery under its form; a store whose address the instance's settings name opens REDIX's page there in a new tab (#162 R1, R2, R4) | `web/shell.storesLine`, `environment.Read` | `redixweb.AppInTheStoresTest.theSignInNamesTheThreeStoresAndASetLinkOpensItsStore` |
| A store with no address stands gray, no link, saying «لم يُنشر REDIX في هذا المتجر بعد» (#162 R5) | `web/shell.storesLine` | `redixweb.AppInTheStoresTest.aStoreWithNoLinkStandsGrayAndSaysWhy` |
| A phone's browser opening the web's address gets the phone page: the stores of #162, why, and «فتح موقع الويب على أي حال» (#176 R1, R2, R4) | `web/shell.Site.home`, `web/shell.onAPhone` | `redixweb.PhoneGetsTheAppPageTest.aPhoneBrowserGetsThePhonePageNotTheSignIn` |
| A computer's browser and a tablet get the sign-in, as before (#176 R3, R5) | `web/shell.onAPhone` | `redixweb.PhoneGetsTheAppPageTest.aComputerBrowserGetsTheSignIn` |
| «فتح موقع الويب على أي حال» opens the sign-in and keeps the choice on that phone for a year (#176 R7) | `web/shell.webAnyway`, `web/shell.choseTheWeb` | `redixweb.PhoneGetsTheAppPageTest.openTheWebAnywayOpensTheSignInAndKeepsTheChoice` |
| Every side-menu item opens its tab | `web/shell.Site.Contents` | `redixweb.WorkInTheShellTest.settingsOpensInATabFromMyAccountAndNoSideMenuItemStandsGray` |
