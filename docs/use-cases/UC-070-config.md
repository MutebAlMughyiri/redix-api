[Documentation](../README.md) › UC-070

# UC-070: Configurable values, and how long the app waits

**What it is for:** keeping values that change without a release in one table, starting with how long the app waits for an answer before it says there is no connection.
**Who uses it:** the app, at start, before anyone signs in, and the server as it starts, for the largest request it reads. The values are changed in the database, the VAT rate on the web, in Settings › VAT rate (redix-api #198).
**Issue:** redix-api #94 "UC-070: Request timeouts from a config table".

## How it works

`config_values` holds one row per setting: its `key`, its `value` as text, and `is_public`, whether the app may read it. Since redix-api #186 "Settings in the database" every setting an instance needs is a row here, its token key and the mail's relay among them, hidden; `GET /config` answers the public rows alone, to anyone, so a hidden one reaches no one. A new row is hidden unless marked. The six below are public.

| Key | Starts at | Means |
| --- | --- | --- |
| `requestTimeoutSeconds` | `10` | How long the app waits for any answer before it says there is no connection and offers to try again |
| `fileTimeoutSeconds` | `120` | How long it waits for a file sent or read: an invoice, a document, a report's PDF or workbook |
| `vatRatePercent` | `15` | The VAT rate, as a percentage, every VAT workbook works the VAT out of each total at, older periods too; changed on the web in Settings › VAT rate by whoever holds ChangeVatRate, each change a History line listed under the field (redix-api #198); REDIX stores no VAT (redix-api #96, D18) |
| `requestSizeMegabytes` | `30` | The largest request the API and the web read, in megabytes: a larger one is refused (400) before any route reads it, so no upload holds more of the server's memory; the largest file a person may send, 25 MB (`fileTooLarge`), fits with its form (redix-api #145 R17). The server reads it as it starts, so a change holds from the instance's next start |
| `pageMost` | `50` | The most rows one page of any list may ask: a larger `take` is answered this many, on every route answered a page at a time, so no read answers a growing list at once (redix-api #212 R6; the owner, 30 Dec 2026, redix-api #235 R4: from 200 by migration 00121) |
| `appMinimumBuild` | `0` | The lowest app build the instance serves: a build below it opens only the update screen; 0 requires none. Each instance sets its own through its settings file, `REDIX_appMinimumBuild=54` (redix-app #129 R1, R2); dev's is 79, app 1.1.7's build, the first to send an entry's last change, which the API now requires (the owner, 28 Dec 2026, `docs/decisions.md`) |
| `Stores__AppStore`, `Stores__GooglePlay`, `Stores__AppGallery` | (empty) | REDIX's page in each store, the links the web's sign-in names (redix-api #162): the app's update screen opens the one its phone updates from, an iPhone the App Store's, an Android phone AppGallery's when Huawei's store installed it and Google Play's otherwise. Prod holds the stores' pages; dev and qa their App Tester pages, the iPhone app's under the App Store and the Android app's under the other two. `appMinimumBuild` rises above 0 only once all three are set (the owner, 1 Jan 2027, redix-app #139 R1, R3, R4, R7) |
| `pictureLimitBytes`, `fileLimitBytes` | `1000000`, `25000000` | The largest picture an entry keeps (under it, `imageTooLarge`) and the largest other file, a document's (at most it, `fileTooLarge`), in bytes, read as each file is kept; every word naming one - «يجب أن يكون الملف أقل من 25 ميجابايت.» - says the limit the server started with, `translations.Read` filling `{pictureMegabytes}` and `{fileMegabytes}` as it reads every word once at the start (findings row 763), so a changed value reaches the words at the instance's next start, as setup.sh's settings import restarts it, and the app shrinks a picture to it (the owner, 24 Nov 2026, redix-api #97 D2). `fileLimitBytes` stays under `requestSizeMegabytes`, or a larger file is refused before its route reads it |

Beside the rows, `GET /config` answers the fixed limits the API's checks hold to, each by its key. They are no configuration value and change only with a release. The app checks a field against the API's own number before it sends anything (redix-api #107 R8):

| Key | Is | Means |
| --- | --- | --- |
| `entryDescriptionMaxLength` | `2000`, `entries.DescriptionMaxLength` | The longest description an entry keeps, counted in characters once trimmed (`invalidDescription`) |
| `nameMaxLength` | `100`, `naming.MaxLength` | The longest name anything of a project may have: an account, a unit, an item, a table (`invalidName`) |
| `transferNotesMaxLength` | `1000`, `accounts.NotesMaxLength` | The longest notes a transfer keeps (`invalidNotes`) |
| `personNameMaxLength`, `mobileMaxLength`, `emailMaxLength` | `100`, `20`, `254`, `users.NameMaxLength` and the like | The longest name, mobile and email a person keeps (`invalidName`, `invalidMobile`, `emailInvalid`) |
| `roleNameMaxLength` | `50`, `users.RoleNameMaxLength` | The longest role name a person has in a project (`invalidRoleName`) |
| `permissionReasonMaxLength` | `500`, `naming.ReasonMaxLength` | The longest reason a permission request or its refusal gives (`invalidReason`) |
| `codeDigits` | `4`, `auth.CodeDigits` | How many digits a code an email carries has, so a code that cannot be right spends none of the tries the API counts (`codeWrong`) |
| `codeLifetimeMinutes` | `2`, `auth.CodeLifetime` | How many minutes a code may be typed, which the app's code screen counts down, and so the app reopens at the code screen only while the code it asked for may still be typed (findings row 445) |
| `projectDescriptionMaxLength`, `projectReasonMaxLength` | `2000`, `500`, `projects.DescriptionMaxLength`, `ReasonMaxLength` | The longest description a project keeps, and the longest reason its rejection gives (`invalidDescription`, `invalidReason`) |
| `projectLocationMaxLength` | `2000`, `projects.LocationMaxLength` | The longest map link a project keeps as its location (`invalidLocation`, redix-api #194) |
| `approvalReasonMaxLength` | `500`, `naming.ReasonMaxLength` | The longest reason an entry's rejection gives (`invalidReason`) |
| `contractNotesMaxLength` | `1000`, `contracts.NotesMaxLength` | The longest notes a contract keeps (`invalidNotes`) |
| `vatNumberMaxLength` | `20`, `suppliers.VatNumberMaxLength` | The most digits a supplier's VAT number has (`invalidVatNumber`, BR-16) |
| `documentNameMaxLength`, `documentGroupMaxLength` | `200`, `100`, `documents.NameMaxLength`, `GroupMaxLength` | The longest name and group a document keeps (`invalidName`, `invalidGroup`) |
| `columnValueMaxLength` | `1000`, `structure.ValueMaxLength` | The longest value an entry gives a text column (`invalidColumnValue`) |

Beside them it answers the lists the app shows as the API keeps them, each member joined by commas, so no list is written out again in the app (findings rows 645, 646):

| Key | Is | Means |
| --- | --- | --- |
| `everyMember` | `seeSummary,seeOthersEntries,seeAccounts,seeAccountHistory,seeSuppliers,seeContracts,seeDocuments`, `access.EveryMember` | The permissions every member holds, which the form adding a person and the one letting a join request in tick, and the only ones ticking asks nothing more than adding (redix-api #208 R5, Q3) |
| `quickRejectionReasons` | `approvals.reasonUnclear,approvals.reasonAmount,approvals.reasonItem,approvals.reasonDuplicate`, `entries.QuickRejectionReasons` | The words a rejection offers to pick rather than type, in the app's reason sheet and the web's alike |

The owner, 7 November 2026: "add time out 10 second for all request. add config table in db to set the time out. later we will use this config table to add any configurable value"; files wait longer, since a 25 MB document or a report built on the server cannot answer in 10 seconds on a phone's network.

```sql
-- Wait 15 seconds from each app's next start.
UPDATE ConfigValues SET Value = '15' WHERE [Key] = 'requestTimeoutSeconds';
```

## On the web

Settings' «نسبة ضريبة القيمة المضافة» opens the rate in force and its changes in the details panel, for everyone signed in; only a holder of ChangeVatRate changes it (redix-api #198).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /details/vat-rate` | The rate in force, its field and Save, and its changes | `200` the panel |
| `POST /vat-rate` | Keeps `rate` through `config.ChangeVatRate`, the server's change, so no project's | `200` the panel again with its new line, and the rate under Settings' line beside it; `200` the panel as typed, saying why, when refused |

## Rules and where they are proven

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The app reads the values before anyone signs in | `config.Map` | `ConfigurableValuesAndHowLongTheAppWaitsTest.theAppReadsHowLongToWaitBeforeAnyoneSignsIn` (.NET's answer held no `requestSizeMegabytes`, so its replay is ported by hand) |
| A value changed in the database is read at the next request | `config.Map`, `config.VatRateOf` | The VAT rate: `redixweb.VatRateTest.whoeverHoldsChangeVatRateChangesTheRateAndItsLineSaysFromAndTo` and `ExportTheVatStatementToExcelAndPdfTest.everySheetOfTheVatWorkbookWorksAtTheRateInForceAndIsTitledWithItsQuarterAndYearAnOlderQuartersToo`; the rest read, not run: no route changes them, so `ConfigurableValuesAndHowLongTheAppWaitsTest.aValueChangedInTheDatabaseIsReadAtTheNextRequest` stays disabled |
| The VAT rate is a number from 0 to 100 with at most two decimals; anything else is refused invalidVatRate and the rate stays (#198 R4), checked by the field in the browser too (R6) | `config.ChangeVatRate`, `web/shell.MoneyField` | `redixweb.VatRateTest.aRateOver100OrWithThreeDecimalsIsRefusedAndTheRateStays` |
| Only a holder of ChangeVatRate, a server-wide permission the first admin holds, changes it; anyone signed in sees it and its changes, the field and Save gray saying why (#198 R7, D2) | `config.ChangeVatRate`, `web/vat.vatRatePanel`, `auth.SeedAdmin` | `redixweb.VatRateTest.withoutChangeVatRateTheRateAndItsChangesShowAndSaveIsGray`, `PermissionsTest.theAdminHoldsEveryServerWidePermissionFromTheFirstStart` |
| Each change writes one History line, from and to, listed under the field newest first; the same rate saved again writes none (#198 R2, R9, G3) | `config.ChangeVatRate`, `config.VatRateChangesOf` | `redixweb.VatRateTest.whoeverHoldsChangeVatRateChangesTheRateAndItsLineSaysFromAndTo` |
| The next VAT workbook works every period at the rate in force, each row's VAT a formula at it (#198 R3). Its naming the rate in each sheet's title (#198 R8) is retired: the title is the accountant's, its quarter and year (the owner, 30 Dec 2026, redix-app #113) | `reports.vatWorkbookOf` | `ExportTheVatStatementToExcelAndPdfTest.everySheetOfTheVatWorkbookWorksAtTheRateInForceAndIsTitledWithItsQuarterAndYearAnOlderQuartersToo` |
| The app reads each fixed limit a check holds to, the API's own constant (#107 R8) | `config.Map`, `server.fixedLimits` | `ConfigurableValuesAndHowLongTheAppWaitsTest.theAppReadsTheFixedLimitsTheChecksHoldToAndThePublicSettingsAlone` |
| The app reads the permissions every member holds and the quick rejection reasons from the API, the web from the same constants (findings rows 645, 646) | `config.Map`, `server.fixedLists`, the app's `AppConfig.everyMember` and `quickRejectionReasons` | `ConfigurableValuesAndHowLongTheAppWaitsTest.theAppReadsThePermissionsEveryMemberHoldsAndTheQuickRejectionReasons` |
| The largest request the server reads is `requestSizeMegabytes`, 30 to start with, read as it starts (the owner, 23 Nov 2026: "make this value 30 MB is configurable in db config table") | `config.RequestSize` | - |
| The largest picture and file are `pictureLimitBytes` and `fileLimitBytes`, a changed value holding at the next file, and every word naming one says the value the server started with (#97 D2, findings row 763) | `config.FileLimitsOf`, `attachments.Keep`, `translations.Read` | `ConfigurableValuesAndHowLongTheAppWaitsTest.theAppReadsTheFixedLimitsTheChecksHoldToAndThePublicSettingsAlone` |
| A body past it is refused before any route reads it, on the API and the web alike | `http.MaxBytesHandler` in `serve` | `KeepAProjectsDocumentsTest.findings137ADocumentsRequestMayHoldAsMuchAsAFormSoAFileOver25MbIsAnsweredRatherThanCutOff` |
| A value that is no whole number of megabytes above 0, or none, stops the server at its start, naming the key | `config.RequestSize` | `SetUpTheEnvironmentAndBaseCodeTest.aRequestSizeThatIsNoWholeNumberAboveZeroStopsTheServerAtItsStartNamingTheKey` |
| `GET /config` answers the rows marked `is_public` alone; a setting kept by the server is hidden unless marked, and a public one stays public when kept again (#186 R3, R4) | `config.Map`, the `PublicValues` query, `SaveValue` | `ConfigurableValuesAndHowLongTheAppWaitsTest.theAppReadsTheFixedLimitsTheChecksHoldToAndThePublicSettingsAlone` |
| Every other setting an instance needs is a hidden row of its own database, read as the server starts after a `REDIX_` variable, which wins and is kept (#186 R1, R6) | `environment.Read`, `config.Stored`, `config.Save` | - |
| Where the database lies comes from the environment alone, and is never kept (#186 R5, R7) | `environment.DatabasePathOf`, `neverKept` | - |
| `redix-server settings export` writes an instance's settings as a settings file holds them, and `settings import` keeps the file on its standard input, so a copied database gets its instance's settings back (#186 R8, R9) | `environment.Lines`, `environment.Kept`, `command` in `cmd/server` | - |
| `pageMost` is read once as the server starts; a value that is no whole number above 0, or none, stops it there, naming the key (redix-api #212 D3). How many rows a page holds when none is asked is no setting: it is each person's own number of rows (redix-api #235 R9, UC-010) | `config.PageMostOf` in `cmd/server` | `SetUpTheEnvironmentAndBaseCodeTest.aPageMostThatIsNoWholeNumberAboveZeroStopsTheServerAtItsStartNamingTheKey` |
| The entries answer the caller's number of rows when no `take` is sent, or one that is no whole number above 0, and `pageMost` at most, after the entry `before` names (redix-api #212 R1, R2, R6, #235 R9) | `paging.Paging.TakeOf`, `entries.Routes.list` | `PagedListsTest.theEntriesAnswerAPageOfTheCallersNumberOfRowsWhenNoTakeIsSentAndBeforeReadsTheNext`, `PagedListsTest.aTakeAbovePageMostIsCutToItAndATakeThatIsNoNumberAnswersTheCallersNumberOfRows` |
| Every history answers the caller's number of rows a page, the app and the web counting a full page by it (#212 R1, R7, #235 R9) | `histories.page`, `web/histories.history.more` | `PagedListsTest.eachHistoryAnswersAPageOfTheCallersNumberOfRows` |
| Every growing list is answered a page at a time - the suppliers, the contracts, the documents, what waits for approval, the periodic reports, the projects registered, the join requests of a project and a person's own, the permission requests and the notifications -: the caller's number of rows first (redix-api #235 R9), `take` of them at most `pageMost` (50), the next after the row `before` names, by its id or a report's number, with no row read twice (redix-api #235 R1-R4, D2, D3) | `paging.PageOf`, `paging.Answer`, `notifications.PageOf` | `PagedListsTest.everyListAPageAtATimeAnswersTheCallersNumberOfRowsFirstAndTheNextAfterBeforeWithNoRowTwice`, `PagedListsTest.aTakeAboveFiftyIsAnsweredFiftyOnEveryPagedList`, `redixweb.PagedListsTest.notificationsShowsEveryNotificationPageAfterPageInTheApisOrderAndNoneTwice` |
| A `before` that names a row the list no longer holds answers `listChanged` (409), and the app and the web read the list again from its first page (redix-api #235 D6) | `paging.PageOf`, `notifications.PageOf`, `entries.startOf` | `PagedListsTest.aBeforeTheListNoLongerHoldsAnswersListChanged`, `redixweb.SuppliersTest.theNextPageAfterASupplierTheProjectDoesNotHoldDrawsSuppliersAgainFromItsFirstPage`, `redixweb.NotificationsTest.theNextPageAfterANotificationThePersonDoesNotHaveDrawsNotificationsAgainFromItsFirstPage`, `redixweb.EntriesTest.theNextPageAfterAnEntryTheProjectNoLongerHoldsDrawsTheEntriesAgainAndTheNextPageAndTheCountOutsideAProjectAreRefused` |
| On the web, a list's next page asked by its address is refused (403) to whoever may not open that list, and is not found (404) for a list there is none of or a project's list outside a project (redix-api #208 R9, #235 R5) | `web/shell.Site.nextPage`, `web/shell.Page.TabRefusal` | `redixweb.PagedListsTest.theNextPageOfAListIsRefusedToWhoeverMayNotOpenItAndAListThereIsNoneOfIsNotFound`, `redixweb.SuppliersTest.theNextPageOfSuppliersIsRefusedByItsAddressWithoutSeeSuppliers` |
| The searches and filters of the paged lists are the API's, one owner each, which the web calls too: what the app kept on the phone is kept on the server (redix-api #235 D7) | `suppliers.Searched`, `contracts.Kept`, `documents.Searched`, `entries.PendingKept`, `notifications.PageOf` | `PagedListsTest.theSearchAndTheFiltersOfThePagedListsKeepWhatTheyKeptOnThePhone`, `redixweb.PagedListsTest.notificationsSearchedHoldsItsPageWithTheMatchesPastAPageOfOthersAndTheMarkKeepsTheSearch` |
| A filter's count and the bell's count are read from the API, since the phone holds only the pages it loaded (redix-api #235 D7) | `contracts.Counted`, `entries.PendingCountOf`, `notifications.UnreadOf` | `PagedListsTest.theCountsAnswerEachFilterAndTheUnreadNotifications` |
| The sync holds the suppliers and the contracts whole, reading their pages one after the other (redix-api #235 D1), and each once (findings row 786) | `sync.listAt`, `sync.whole` | `PagedListsTest.theSyncHoldsTheSuppliersAndTheContractsWhole` |
| A build below `appMinimumBuild` opens only the update screen, at start and on coming back to the screen, offline by the minimum last read; at or above it, or while it is 0, the app opens as before (redix-app #129 R1, R3, R5, R6, R7): its Update button opens REDIX's page in the store the phone updates from (redix-app #139 R2, R5), and nothing kept on the phone is lost to it | The app's `AppConfig.mustUpdate`, `Store.of` and its router's redirect | Patrol `update/force_update_test.dart`; `ConfigurableValuesAndHowLongTheAppWaitsTest` reads the keys |
| A settings file, or a variable at the start, that leaves `appMinimumBuild` above 0 while a store's link is empty is refused, naming each empty link, and keeps nothing it named, so the update screen always has somewhere to send the phone (the owner, 1 Jan 2027, redix-app #139 R4) | `environment.UpdateLinked`, `config.Save` | `ConfigurableValuesAndHowLongTheAppWaitsTest.aMinimumBuildIsRefusedWhileAStoresLinkIsEmptyAndKeepsNothing`, `ConfigurableValuesAndHowLongTheAppWaitsTest.withEveryStoresLinkSetTheMinimumRisesAndTheAppReadsTheLinks` |
| The one update link an instance held, `appUpdateLink`, went into each store's link still empty, and a link already set stayed; the three are public (migration 00128, redix-app #139, one shape only) | `00128_store_links.sql` | `ConfigurableValuesAndHowLongTheAppWaitsTest.aDatabaseHoldingTheOneUpdateLinkUpgradedHoldsItInEachEmptyStoresLink` |
