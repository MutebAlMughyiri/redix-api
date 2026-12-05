[Documentation](../README.md) › UC-007

# UC-007: Manage users

**What it is for:** correcting a person's name, mobile and email (FR-02), and making a person inactive in one project and active again (redix-api #126). Changing the email is how someone who lost their mailbox gets back in (redix-api #190 R7); there is no password to reset.
**Who uses it:** a project manager, for someone only in projects they manage (BR-29, BR-33); making someone inactive, whoever manages the users of that one project. A new login is created inside a project: see UC-008.
**Issue:** redix-api #25; the app side is redix-app #27.

## Endpoints

A login is shared across projects, so changing one needs `ManageUsers` in every project it is in, and a login holding a system permission can never be changed here. Otherwise it answers `403` `otherProject`, because another email could let a manager sign in to another project or as the admin. Making someone inactive is per project, so it needs `ManageUsers` in that project alone, and is allowed for a shared login.

| Endpoint | Purpose | Answers |
| --- | --- | --- |
| `PUT /users/{userId}` | Changes a user's name, mobile and email (redix-api #127); the sign-in codes then go to the new email | `200` the user; `400` `invalidName`, `invalidMobile`, `emailInvalid`; `409` `mobileTaken` or `emailTaken`; `404` |
| `POST /projects/{projectId}/users/{userId}/disable` | Disable: he can no longer open this project; it shows gray on his project list with «حسابك غير مفعّل في هذا المشروع.», and if he is inside it, the list replaces it at his next action, when the app opens or comes back, or within 15 minutes. His permissions and entries stay. Inactive already changes nothing | `200` the user; `409` `lastManager`; `404` someone not in the project; `403` without `ManageUsers` in it |
| `POST /projects/{projectId}/users/{userId}/enable` | Enable: he opens it again, with everything as before. Active already changes nothing | `200` the user; `404` someone not in the project; `403` without `ManageUsers` in it |

A user answers as `{ id, displayName, mobile, email, projects }`, with `lastSeenAt` in a project's list; each of `projects` says `isInactive` for that project. The login-wide `/users/{userId}/disable` and `/enable` and `Users.IsActive` went with redix-api #126 (D3): someone inactive in every project still signs in, to their project list.

## Tables

| Table | Holds |
| --- | --- |
| `InactiveMembers` | One row per person per project he is inactive in (redix-api #126); no row is active |

## Rules and where they live

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| A new user signs in with a code sent to the email they were added with (AC-02.1, redix-api #190 D7) | `users.Create` | `TestAC02_1_ANewPersonIsKeptAsTypedAndSignsInWithACode` |
| An email names one account and a mobile at most one, whatever the email's case (redix-api #190 D3, R17) | The unique indexes, `users.RefusalOfEmail`, `users.refusalOfDetails` | `TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated`, `TestR190_D12_R17_APersonWithNoNameGoesByTheirEmailUntilTheyTypeOne` |
| Each field has its limit | `users.refusalOfDetails`, `users.RefusalOfEmail` | `TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated` |
| Editing changes the name, mobile and email, and nothing else | `users.EditDetails` | `TestUC007_R190_R7_WhoeverManagesUsersChangesAnothersEmailWhichIsHowALostMailboxIsRecovered` |
| The manager changes a person's email, or keeps it, to a well-formed one no other account holds (AC-55.1, R9); the code then goes there, and the one before opens nothing of theirs (redix-api #190 R7) | `users.EditDetails`, `users.RefusalOfEmail` | `TestUC007_R190_R7_WhoeverManagesUsersChangesAnothersEmailWhichIsHowALostMailboxIsRecovered`, `TestAC56_1_AnEmailThatIsNotOneOrIsTakenIsRefused` |
| A new email the manager gives signs its person out of every device, phone and browser; one kept, in other capitals or not, signs no one out (findings row 440, the owner, 5 Dec 2026) | `users.ChangeEmail`, `RevokeOtherDevices` | `TestRow440_AnEmailAManagerChangesSignsItsPersonOutOfEveryDevice` |
| A mobile is ASCII digits with a leading `+` at most, or empty, for a user or a supplier; one owner | `users.IsAcceptableMobile` | `TestFR02_AC55_1_D1_R9_ANewPersonIsRefusedForEachReasonAndNothingIsCreated`, `TestAC02_1_ANewPersonIsKeptAsTypedAndSignsInWithACode`, `TestR190_D12_R17_APersonWithNoNameGoesByTheirEmailUntilTheyTypeOne`, `TestBR16_R107_D1_ASupplierIsRefusedForItsNameVatNumberMobileOrItem` |
| A manager makes someone inactive in his project and active again, and he keeps what he holds there (redix-api #126, D1, R7) | `users.Routes.disable`, `Enable` | `TestR1_D1_R7_R9_AManagerMakesSomeoneInactiveAndActiveAgainAndTheyKeepWhatTheyHold` |
| Every route of a project he is inactive in refuses him as for a project he is not in; his other projects work with the same session (R5) | `access.Book.Of` | `TestR5_EveryRouteOfAProjectSomeoneIsInactiveInRefusesThemAndTheirOtherProjectWorks` |
| His project list keeps a project he is inactive in, saying so and holding nothing (R2, D2) | `projects.List`, `projects.sight.view` | `TestR2_D2_TheProjectListKeepsAProjectSomeoneIsInactiveInHoldingNothingUntilTheyAreTakenOut` |
| Someone inactive in every project signs in and renews as anyone does, their list saying so (D3, R2) | `auth.Sessions.SignIn`, `projects.List` | `TestAC37_2_ADefaultProjectSomeoneIsInactiveInIsSkippedNotClearedAndComesBack`, `TestR2_D2_TheProjectListKeepsAProjectSomeoneIsInactiveInHoldingNothingUntilTheyAreTakenOut` |
| A project's last active manager cannot be made inactive there, by anyone (BR-29, R8) | `users.isTheLastManager` | `TestBR29_TheLastActiveManagerKeepsManagingUsers` |
| Making inactive and active again each write a History line (R9, AC-21.1) | `users.Routes.disable`, `Enable` | `TestR1_D1_R7_R9_AManagerMakesSomeoneInactiveAndActiveAgainAndTheyKeepWhatTheyHold` |
| Doing it twice changes nothing, at the same moment too (findings row 190): a second disable meets the unique index, a second enable finds the row already gone, and each answers as saved | `users.Routes.disable`, `Enable`, `changes.Change.Save` | `TestR126_Row190_DoingItAgainChangesNothing` |
| Only whoever manages the project's users makes someone inactive, and only someone in it | `users.Map`, `users.answerInProject` | `TestR126_OnlyWhoeverManagesItsUsersMakesSomeoneInactiveAndOnlySomeoneInIt` |
| Taking someone out of the project ends his being inactive there, so added again he arrives active | `users.Routes.take` | `TestUC126_TakingReadProjectTakesSomeoneOutWithTheirRoleNameAndBeingInactive` |
| A user's answer says inactive for each project, and nothing for the whole login | `UserProjectView`, `UserView` | `TestR1_D1_R7_R9_AManagerMakesSomeoneInactiveAndActiveAgainAndTheyKeepWhatTheyHold` |
| A login is changed only by someone who manages every project it is in, and never the admin's (BR-33) | `users.Routes.mayChange` | `TestBR33_ALoginIsChangedOnlyByWhoManagesEveryProjectItIsInAndNeverTheAdmins` |
| Every change is in the History table | `history.Write` | `TestAC02_1_ANewPersonIsKeptAsTypedAndSignsInWithACode`, `TestUC007_R190_R7_WhoeverManagesUsersChangesAnothersEmailWhichIsHowALostMailboxIsRecovered` |

## Left to later use cases

A cash custody created with the user (UC-015).
