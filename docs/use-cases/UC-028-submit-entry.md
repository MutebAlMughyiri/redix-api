[Documentation](../README.md) › UC-028

# UC-028: Submit an entry for approval

**What it is for:** moving a draft into Finance's inbox.
**Who uses it:** whoever holds `SendEntries`, on an entry they entered (redix-api #208 R3); whoever holds `ManageAnyEntry`, which is Finance, on anyone's rejected entry, never on another person's draft (BR-42). An entry of a table one sees reads for its author always and for anyone else holding `SeeOthersEntries` (redix-api #208 D10), but a draft only for its author.
**Issue:** redix-api #45. It has no app issue.

## How it fits together

An entry sent as it is recorded goes through its own route's checks. One saved as a draft is sent here, by reading what the ledger holds. The rule of its columns is the same one: `entries.missingOf` answers for a request and for the rows of a draft alike.

`POST .../submit` answers each required column the entry left empty under `missing` (FR-41), so a person fixes them all at once; a missing file stops nothing (D3). The app sends a draft from its row on Entries (redix-app's `OpenedEntry.send`), and a draft that lacks something is changed first in Add entry (UC-033).

Telling Finance belongs to UC-036 "Send push notifications": nothing is faked here, and the History table records who sent what. `entry_decisions` belongs to UC-032 "Approve or reject entries", the first to need it.

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `GET /projects/{id}/entries?take=&before=&text=&mine=&kinds=&statuses=&from=&to=&number=` | `ReadProject` | The entries the caller may see (BR-31, BR-42), newest first, each with its `number`, «رقم القيد» (FR-54): the newest `take` of them, the caller's number of rows (redix-api #235 R9) when `take` is none or no whole number above 0, and `pageMost` at most (redix-app #105, redix-api #212); `before` an entry's id, after which the page begins, so Show more reads the next page alone, `400` `listChanged` (409) for one the project does not hold, as every list a page at a time answers it (findings row 383, redix-api #235 D6); `text` matched against the item, its table, the supplier, who entered it and the amount, Arabic spelling read alike; `mine` the caller's own; `kinds` and `statuses` repeated for several; `from` and `to` ISO days, both included (redix-app #104, `entries.search`); `number` the one entry with that «رقم القيد», 0 for any (redix-api #128, D4); `attachable=true` those the caller may put a file on (UC-039, redix-app #115 D6). |
| `GET /projects/{id}/entries/count?text=&mine=&kinds=&statuses=&from=&to=&number=` | `ReadProject` | `{"shown", "seen"}`: how many of the entries the caller sees the search keeps, and how many they see, the line «عدد القيود: 12 من 48» under the filters, asked once the list is drawn so it never waits for the count (the owner, 24 Nov 2026, findings row 337) |
| `GET /projects/{id}/entries/{entryId}` | `ReadProject` | The entry, with what its kind has. What it does not have comes empty, with an empty `entryId`. `attachments` holds every file it carries, the oldest first, each with its `attachmentId`, `role`, `fileName`, `contentType` and `uploadedAt`, which its page lists (UC-039, redix-app #115 AC-49.10, `AttachASharedFileToARecordedEntryTest._10eR5AnEntryWithAFileIsListedAndKeepsBothFilesAfterTheAttach`, `AttachASharedFileToARecordedEntryTest._10gR9TheEntrysPageCarriesEveryFileItHoldsTheOldestFirstEachWithItsRoleNameTypeAndDate`). `lastChange` is its last change, the id of the newest History line about it or one of its parts, which a change of it sends back (UC-033, the owner, 28 Dec 2026) |
| `GET /projects/{id}/entries/{entryId}/row` | `ReadProject` | The entry as the lists show it, so an opened entry says where it stands and offers what can be done to it whichever list opened it (findings row 201); `404` for one the caller does not see (BR-31, BR-42) |
| `POST /projects/{id}/entries/{entryId}/submit` | `SendEntries` | Sends a draft or a rejected entry. Answers `notYourEntry`, `entryNotSubmittable` or `entryIncomplete` with `missing` |

## Tables

No new table. `Permission.ManageAnyEntry` is ticked per person (UC-009).

## Rules

The tests are in redix-api-automation, `redixapi.SubmitAnEntryForApprovalTest` most of them.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The entries list gives only what the search keeps - the kinds asked for, the text an entry holds -, newest first, a page of `take` at a time (redix-app #104) | `entries.Routes.list`, `entries.searchOf` | `ListPendingEntriesWithTheirInvoicesTest.theListGivesOnlyWhatTheSearchKeepsTheNewestFirstAPageAtATime` |
| Where entries stand (`statuses`), whose they are (`mine`) and their period (`from`, `to`) are read from the query (redix-app #104) | `entries.searchOf` | `ListPendingEntriesWithTheirInvoicesTest.whereEntriesStandWhoseTheyAreAndTheirPeriodAreReadFromTheQuery` |
| The count under the filters is the entries the search keeps of those the caller sees (BR-31, BR-42), and those they see, read on its own request (findings row 337) | `entries.Counted` | `ListPendingEntriesWithTheirInvoicesTest.theCountIsWhatTheSearchKeepsOfWhatTheCallerSees` |
| A complete draft becomes pending | `entries.Routes.submit` | `SubmitAnEntryForApprovalTest.aDraftWithItsFileIsSentAndIsPending` |
| D3: a draft with no file is sent, and takes its file later (D15); AC-09.1 and the exceptions list retired with simple expense (redix-api #96) | `MissingOfAsync` | `RecordAPurchaseExpenseTest.aDraftWithNoFileIsSentLaterWithNoFile` |
| FR-41: each required column is named | `entries.missingOf` | `SubmitAnEntryForApprovalTest.everyRequiredColumnLeftEmptyIsNamed`, `SubmitAnEntryForApprovalTest.whatADraftHoldsIsWhatAnswersItsColumns` |
| D16: a contractor payment is sent with or without its receipt, and once sent waits on its contract | `entries.missingOfEntry`, `contracts.MoneyOf` | `SubmitAnEntryForApprovalTest.aDraftContractorPaymentIsSentWithOrWithoutItsReceiptAndWaitsOnItsContract` |
| Only a draft or a rejected entry | `entries.Routes.submit` | `ApproveOrRejectEntriesTest.aRejectedEntryIsSentAgainAndCountsOnlyOnceApproved`, `ApproveOrRejectEntriesTest.anApprovedEntryCountsAndMarksWhenItWasApproved`, `SubmitAnEntryForApprovalTest.anEntryAlreadySentCannotBeSentAgain` |
| BR-42: a draft is its author's alone until it is sent; Finance sends anyone's rejected entry again | `entries.seenEntry`, `entries.mayHandle` | `SubmitAnEntryForApprovalTest.fieldSendsTheirOwnEntryAndNotAnothersAndFinanceSendsAnyonesRejectedEntryButNotTheirDraft`, `SubmitAnEntryForApprovalTest.whoHoldsNoSendEntriesCannotSendAnEntry`, `EditOrDeleteAnUnapprovedEntryTest.someoneWhoReadsSeesEverySentEntryWithItsStatusAndNoOneElsesDraft`, `EditOrDeleteAnUnapprovedEntryTest.nobodyButItsAuthorSendsChangesDescribesDeletesOrAttachesToADraft`, `EditOrDeleteAnUnapprovedEntryTest.onceSentTheManagerReadsAndChangesItBeforeApproval`, `SubmitAnEntryForApprovalTest.aDraftIsItsAuthorsAloneUntilItIsSent` |
| Findings row 201: an opened entry reads itself by its id; someone else's draft is not found | `entries.Routes.row` | `SubmitAnEntryForApprovalTest.row201AnOpenedEntryReadsItselfByItsId`, `SubmitAnEntryForApprovalTest.row201SomeoneElsesDraftAndAnEntryThatDoesNotExistAreNotFound`, `EditOrDeleteAnUnapprovedEntryTest.aListRowCarriesItsNotesAccountAndPaymentMethod`, `EditOrDeleteAnUnapprovedEntryTest.theListGivesTheNewestAsManyAsAskedAndEveryOneWhenNotAsked` |
| BR-33 and a finished project | `access.Gate.Changes`, the query by project | `SubmitAnEntryForApprovalTest.anEntryOfAnotherProjectIsNotFoundAndSomeoneOutsideIsRefused`, `SubmitAnEntryForApprovalTest.aFinishedProjectSendsNothing` |
| FR-21: sending is in the History table | `history.Write` | `SubmitAnEntryForApprovalTest.sendingIsInTheHistoryAndARefusalIsNot` |
| AC-54.1, R5: every entry has «رقم القيد», one more than the last its project gave, counted within the project (redix-api #128) | `entries.add` | `SubmitAnEntryForApprovalTest.aKeptEntryHasANumberAndTheNextOneKeptInTheProjectHasTheNext`, `SubmitAnEntryForApprovalTest.eachProjectCountsItsOwnAndTakesNoneOfAnotherProjectsNumbers` |
| AC-54.2, R3: given when the server first keeps the entry, so a draft and a pending entry have theirs; a deleted draft leaves a gap, and an upload sent again takes no other (D1, D3) | `entries.add`, `entries.Routes.record` | `SubmitAnEntryForApprovalTest.aDraftAndAPendingEntryHaveTheirNumberAndADeletedDraftLeavesItsNumberUnused`, `SubmitAnEntryForApprovalTest.anUploadSentAgainAnswersItsNumberAndTakesNoOther` |
| AC-54.3: changing, moving to another table, approving, removing and restoring keep the number | `entries.Change` (the entry's row is kept) | `SubmitAnEntryForApprovalTest.changingMovingApprovingRemovingAndRestoringAnEntryKeepsItsNumber` |
| D3, G1: entries arriving at once each take their own number, by one atomic `UPDATE … RETURNING` on the project's counter; the unique index `ix_entries_project_id_number` refuses a second | `entries.add`, `db/migrations/00074_baseline.sql` | `SubmitAnEntryForApprovalTest.entriesArrivingAtTheSameMomentEachTakeANumberOfTheirOwn` |
| AC-54.5, R9: `number` lists that entry alone, with every other filter; one the caller may not see lists nothing, as a number no entry has | `entries.search.keeps`, `entries.seenEntry` | `SubmitAnEntryForApprovalTest.theNumberFilterListsThatEntryAloneAndANumberNoEntryHasListsNothing`, `SubmitAnEntryForApprovalTest.aNumberOfAnEntryThePersonMayNotSeeListsNothingAsANumberNoEntryHas` |
| AC-54.8: the entries that existed before are numbered once by their date, then by when they were made; each project's counter is its last. **Retired with SQL Server (redix-api #140):** the migration ran once on .NET's database; Go's schema starts with every entry numbered by `entries.add` | - | - |
| NFR-05: a list of 1,000 entries answers within two seconds, and the periodic report holding them is issued within five (measured 27 Nov 2026: 165 ms and 214 ms) | `entries.Routes.list`, `reports.Routes.issue` | `ListPendingEntriesWithTheirInvoicesTest.aThousandEntriesAreListedWithinTwoSecondsAndTheirReportIssuedWithinFive` |
| Findings row 383: a page begins after the entry its `before` names, wherever it falls among the batches; an id the project holds no entry by answers `listChanged` (409), and the app and the web read the list again from its first page (redix-api #235 D6) | `entries.startOf` | `ListPendingEntriesWithTheirInvoicesTest.aPageBeginsAfterTheEntryItsBeforeNames` |
| An entry reads back whole | `entries.Routes.read` | `SubmitAnEntryForApprovalTest.readingADraftAnswersWhatItsKindHasAndEmptyForTheRest`, `SubmitAnEntryForApprovalTest.readingACreditNoteAnswersWhatItIsLinkedTo`, `RecordAPurchaseExpenseTest.aPurchaseThatNamesASupplierKeepsItsRow` |
| A rejected revenue entry is sent again and waits once more; it has no columns to check | `entries.Routes.missingOf` | `SubmitAnEntryForApprovalTest.aRejectedRevenueEntryIsSentAgainAndWaitsOnceMore` |
| BR-31: an entry read by its id answers 404 to anyone its table is not ticked for (#184); the list and the single read share one filter | `entries.seenEntry`, `Read` | `SubmitAnEntryForApprovalTest.moneyInATableReadByItsIdIsLeftToWhoeverHasThatTableTickedAndWhoeverManagesUsers`, `KeepCapitalAsTablesTest.anEntryIsNamedByItsTableAndItsItemAndByOneNameWhenTheyAreTheSame`, `RecordAVatRefundOrSaleRevenueTest.revenueWaitsForApprovalCountsOnceApprovedAndReachesItsAccount` |

## On the web: the entries and the details panel (redix-api #166)

The web's Entries tab is the app's list in the shell: the same search and filters, sent by the same names, read by `entries.Listed`, the function `GET /projects/{id}/entries` calls too; a page at a time, Show more adding the page after the last row under the rows (`GET /entries-more?before=`), as a history's does (findings row 383). A row's click or Enter shows the entry in the shell's details panel from `entries.RowOf`, the row `GET /projects/{id}/entries/{entryId}/row` answers; Up, Down, Home and End move along the list with the panel following, and Esc hides it. Its pages are in `go-backend/web` (`entries.go`, `entries.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/entries?text=&mine=&kinds=&statuses=&from=&to=&number=` | The Entries tab, filtered, its first page | `200` the tab's content |
| `GET /entries-count` and the filters | The line under the filters, «عدد القيود: 12 من 48»: the entries the search keeps of those the person sees, asked once the list is drawn, so the list never waits for it (findings row 337) | `200` the line; `404` outside a project |
| `GET /next/entries?before=` and the filters | The page after the entry `before` names, asked by the mark under the list as it scrolls into view (redix-api #235 R5) | `200` its rows, added under the list's, and the mark again or its deletion out of band; for a `before` the project no longer holds, the tab again from its first page |
| `GET /details/entry/{id}` | An entry in the details panel; `?asking=remove` asks before Remove | `200` the panel's content; `404` for one the person does not see |
| `POST /entry/{id}/approve`, `/send`, `/remove` | An entry's action from the panel, through `entries.ApproveEach`, `Submit` or `Remove` in one change (`changes.Writer.Run`), behind the gate the app's route has | `200` the panel saying what it did or why not, the entry's row beside it; `403` without the action's permission; `404` for an action there is none of |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The list shows what the person sees, and the filters narrow it as the app's do | `entries.Listed` | `redixweb.EntriesTest.theEntriesTabListsTheProjectsEntriesNewestFirstWithTheirStatus`, `redixweb.EntriesTest.aStatusFilterNarrowsTheListAndClearBringsItAllBack` |
| Scrolling to the end of the list adds the page after the last row, with the same filters, reading no row shown again, with no Show more button (findings row 383, the owner, 30 Dec 2026, redix-api #235 R5) | `web.site.entriesNext`, `nextPageMark` | `redixweb.EntriesTest.scrollingToTheEndAddsThePageAfterTheLastRowAndTheMarkGoesOnceNoOlderEntryIsLeft` |
| A row opens its entry in the details panel; an entry the person does not see is not shown (BR-31) | `entries.RowOf` | `redixweb.EntriesTest.aRowOpensItsEntryInTheDetailsPanelTheArrowsMoveItAndEscHidesIt` |
| A rejected entry says why | `web.entryPanel` | `redixweb.ChangeEntryTest.aRejectedEntrySaysWhyInItsPanelAndItsChangeReadsFixAndOpensTheFormWithItsAmount` |
| An entry's files are each named by its role and handed over from its panel, a picture shown as it is (#175 D3) | `entries.Row.Files`, `web.keptFile` | `redixweb.AddEntryTest.addEntryKeepsTheInvoiceChosenThroughAChangeOfTableAndTheEntrysPanelHandsItOver` |
| Whoever approves approves a waiting entry from the panel, and its row follows; a second approval says it was decided (FR-19) | `entries.ApproveEach`, `web.site.entryAction` | `redixweb.EntriesTest.theManagerApprovesAWaitingEntryFromThePanelAndItsRowFollows` |
| A draft is sent; Remove asks first, then the entry leaves the list, an approved one removed softly (UC-033, redix-api #119) | `entries.Submit`, `entries.Remove` | `redixweb.ChangeEntryTest.aDraftIsSentFromItsPanelAndThenWaitsForApproval`, `redixweb.ChangeEntryTest.removeAsksFirstAndCancelKeepsTheDraftWhileRemoveTakesItOutOfTheList` |
| An approved entry removed softly offers «تراجع» for six seconds, as the app's bar does, which brings it back to its place in the list for whoever holds `RestoreEntries`, gray saying the permission it needs to anyone else; the rule is `entries.Restore`, which the app's `POST /projects/{projectId}/entries/{entryId}/restore` calls too and which reads the entry inside the change (the owner, 27 Dec 2026: "Web gets «تراجع» too", findings row 608) | `entries.Restore`, `web.entryGone` | `redixweb.ChangeEntryTest.anApprovedEntryRemovedOffersUndoWhichBringsItBackToItsPlaceInTheList`, `redixweb.ChangeEntryTest.undoAfterRemovingAnApprovedEntryIsGoneSixSecondsLater`, `redixweb.ChangeEntryTest.undoStaysGraySayingThePermissionItNeedsForWhoeverMayRemoveAnApprovedEntryButNotRestoreIt` |
| An action is gated as the app's route is: its permission, and a finished project changes nothing (AC-04.1) | `web.actionNeeds`, `web.page.finished` | `redixweb.ChangeEntryTest.inAFinishedProjectADraftsActionsStayGraySayingTheProjectIsFinished`, `redixweb.ChangeEntryTest.withoutDescribeEntriesEditDescriptionStandsGraySayingItNeedsThatPermission` |
