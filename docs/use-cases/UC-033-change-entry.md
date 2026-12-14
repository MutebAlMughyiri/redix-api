[Documentation](../README.md) › [Use cases](../README.md) › UC-033, UC-034, UC-035

# UC-033, UC-034, UC-035: Change an unapproved entry, keep the approved version, remove an approved one

**Purpose:** correct an entry before it is approved, and only then. What is approved never changes (BR-11); a mistaken approved entry is removed softly, by its own permission (redix-api #119). There is no reversing an entry (the owner, 12 Nov 2026: «لايوجد شيء اسمه عكس القيد. اما حذف و مرتجع بالسالب»).

| Route | Who | What it does |
| --- | --- | --- |
| `PUT /projects/{id}/entries/{entryId}` | Whoever may enter its table (redix-api #110) | Replaces what it holds, through every check a new one passes, whatever its table; moved to a table of another kind, it becomes that kind |
| `DELETE /projects/{id}/entries/{entryId}` | `DeleteEntries` before approval, `RemoveApprovedEntries` after it | Removes one never approved: one's own draft or rejected entry, or with `ManageAnyEntry` anyone's or one waiting. Removes an approved one softly: marked `Removed`, it leaves every list and figure, and stays in the database with its history. Without the permission the entry asks for, `403` |
| `PUT /projects/{id}/entries/{entryId}/description` | `RecordEntries` | Changes its description, «الوصف», even once approved (redix-api #129) |

**Removing an approved entry** (redix-api #119, D1): `RemoveApprovedEntries` is ticked per person per project, and nobody holds it until it is ticked, not even whoever starts the project. A removed entry is `entries.removed`: no list shows it, reading it by its id answers `404`, and since every figure counts only approved entries (BR-10), it leaves the summary, its account, its item, its table and its contract's paid amount as if never approved; it stays in its table, which is not deleted while it holds it (redix-api #193 G16). A periodic report issued before keeps it as issued (BR-26), so the next report shows the difference (D2). Entries reversed before redix-api #119 stay as two ordinary approved entries, the entry and its opposite, so no figure moved (D5); the History line their opposite wrote stays, since History never changes (AC-21.1), and the histories read it as an approval.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 398 (the owner, 24 Nov 2026): every entry row carries `changeRefusal`, the code a change of it by the caller would be refused with now - `projectFinished`, `entryApproved`, `notYourEntry`, `entryWaitingForDecision`, `unknownTable` - empty while they may: the app grays Edit and writes that code's words under it, the web offers Change only while it is empty | `entries.changeRefusal`, `entries.Row.ChangeRefusal` | `entries.ListPendingEntriesWithTheirInvoicesTest.aRowSaysWhyItsCallerMayNotChangeIt` |
| An author changes their draft, and it holds the new values | `entries.Routes.change`, `entries.replace` | `EditOrDeleteAnUnapprovedEntryTest.theFieldChangesTheirOwnDraftAndNotSomeoneElses`, `EditOrDeleteAnUnapprovedEntryTest.anEditGoesThroughTheChecksOfANewEntry`, `EditOrDeleteAnUnapprovedEntryTest.whatWaitsForADecisionIsNeitherChangedNorDeletedByTheField` |
| A change keeps who entered it and when | `entries.replace` | `EditOrDeleteAnUnapprovedEntryTest.aRejectedEntryIsFixedAndSentAgainInOneEditAndKeepsWhoEnteredItAndWhen` |
| Every change is in the History table, before and after | `history.Write` | `EditOrDeleteAnUnapprovedEntryTest.aRejectedEntryIsFixedAndSentAgainInOneEditAndKeepsWhoEnteredItAndWhen` |
| An edit goes through the checks of a new entry | `entries.Routes.record` | `EditOrDeleteAnUnapprovedEntryTest.theFieldChangesTheirOwnDraftAndNotSomeoneElses`, `EditOrDeleteAnUnapprovedEntryTest.anEditGoesThroughTheChecksOfANewEntry`, `EditOrDeleteAnUnapprovedEntryTest.whatWaitsForADecisionIsNeitherChangedNorDeletedByTheField` |
| A rejected entry is fixed and sent in one edit | `entries.replace` | `EditOrDeleteAnUnapprovedEntryTest.aRejectedEntryIsFixedAndSentAgainInOneEditAndKeepsWhoEnteredItAndWhen` |
| An edit does not call its own file or number a repeat | The `editing` id | `AttachASharedFileToARecordedEntryTest.anEditSendingBackAFileTheEntryHoldsKeepsItOnce` |
| The field cannot change what waits, or someone else's | `entries.refusalOfChange` | `EditOrDeleteAnUnapprovedEntryTest.theFieldChangesTheirOwnDraftAndNotSomeoneElses`, `EditOrDeleteAnUnapprovedEntryTest.anEditGoesThroughTheChecksOfANewEntry`, `EditOrDeleteAnUnapprovedEntryTest.whatWaitsForADecisionIsNeitherChangedNorDeletedByTheField` |
| Finance changes anything before approval | `entries.refusalOfChange` | `EditOrDeleteAnUnapprovedEntryTest.someoneWhoReadsSeesEverySentEntryWithItsStatusAndNoOneElsesDraft`, `EditOrDeleteAnUnapprovedEntryTest.nobodyButItsAuthorSendsChangesDescribesDeletesOrAttachesToADraft`, `EditOrDeleteAnUnapprovedEntryTest.onceSentTheManagerReadsAndChangesItBeforeApproval`, `SubmitAnEntryForApprovalTest.aDraftIsItsAuthorsAloneUntilItIsSent` |
| AC-16.2: an edit arriving after approval is refused, and the server's version stays | `entries.refusalOfChange` | `EditOrDeleteAnUnapprovedEntryTest.notesHoldTwoThousandCharactersAndChangeOnAnApprovedEntry`, `EditOrDeleteAnUnapprovedEntryTest.anApprovedEntryStaysAsTheServerKeepsIt` |
| AC-50.2: an approved entry's description may change, and deleting is not enough to remove it | `entries.Describe`, `Delete` | `EditOrDeleteAnUnapprovedEntryTest.notesHoldTwoThousandCharactersAndChangeOnAnApprovedEntry`, `EditOrDeleteAnUnapprovedEntryTest.anApprovedEntryStaysAsTheServerKeepsIt` |
| Findings row 525 (the owner, 12 Dec 2026): «وصف القيود» has its control, «تعديل الوصف» on an opened entry in the app and the web, which changes the description alone, an approved entry's too; it stands gray without the permission and, on another's entry, without ManageAnyEntry, as `Describe` decides (redix-api #208 R1) | `entries.Describe`, `web.site.entryAction`, `web.page.describeRefusal` | `redixweb.EntriesTest.editDescriptionChangesAnApprovedEntrysDescriptionAloneAndTheEntryStaysApproved`, `redixweb.EntriesTest.withoutDescribeEntriesEditDescriptionStandsGraySayingItNeedsThatPermission`, `redixweb.EntriesTest.anotherPersonsEntryAsksManageAnyEntryBesideDescribeEntriesBeforeEditDescriptionWorks` |
| A deleted entry leaves only the History table | `entries.Delete` | `EditOrDeleteAnUnapprovedEntryTest.aBillNotApprovedIsDeletedDraftWaitingOrRejectedAndItsHistoryStays`, `EditOrDeleteAnUnapprovedEntryTest.deletingIsAPermissionOfItsOwn` |
| A bill not approved is removed, whether a draft, waiting or rejected | `entries.Routes.delete` | `EditOrDeleteAnUnapprovedEntryTest.aBillNotApprovedIsDeletedDraftWaitingOrRejectedAndItsHistoryStays`, `EditOrDeleteAnUnapprovedEntryTest.deletingIsAPermissionOfItsOwn` |
| Deleting is its own permission | `entries.Routes.delete` | `EditOrDeleteAnUnapprovedEntryTest.aBillNotApprovedIsDeletedDraftWaitingOrRejectedAndItsHistoryStays`, `EditOrDeleteAnUnapprovedEntryTest.deletingIsAPermissionOfItsOwn` |
| AC-50.1, FR-50: whoever holds the removal removes an approved entry softly, and the History table says who and when | `entries.Routes.delete` | `RemoveAnApprovedEntryTest.whoeverHoldsTheRemovalRemovesAnApprovedEntryAndTheHistorySaysWho`, `RemoveAnApprovedEntryTest.aRemovedEntryComesBackWithEveryFigureAndTheHistorySaysWho` |
| AC-50.1: without the removal an approved entry stays, whatever else they hold | `entries.Routes.delete` | `RemoveAnApprovedEntryTest.withoutTheRemovalAnApprovedEntryStaysWhateverElseOneHolds`, `PermissionsTest.whoeverRegistersAProjectHoldsEveryPermissionOfAProjectInItButRemovingAndRestoringApprovedEntries` |
| D1: nobody holds the removal until it is ticked | `users.TickStarter` | `RemoveAnApprovedEntryTest.withoutTheRemovalAnApprovedEntryStaysWhateverElseOneHolds`, `PermissionsTest.whoeverRegistersAProjectHoldsEveryPermissionOfAProjectInItButRemovingAndRestoringApprovedEntries` |
| D1: the removal alone deletes nothing that is not approved | `entries.Routes.delete` | `RemoveAnApprovedEntryTest.theRemovalAloneDeletesNothingThatIsNotApproved` |
| D1: a removed entry leaves every list and is not found by its id | `entries.Routes.seenBy`, `entries.Routes.entry` | `RemoveAnApprovedEntryTest.aRemovedEntryLeavesEveryListAndIsChangedNoMore` |
| D1: a removed entry is not removed, changed or noted again | `entries.Routes.entry` | `RemoveAnApprovedEntryTest.aRemovedEntryLeavesEveryListAndIsChangedNoMore` |
| D1: a removed entry leaves the summary, its account and its item | BR-10, approved entries only | `RemoveAnApprovedEntryTest.aRemovedEntryLeavesTheSummaryItsAccountAndItsItem` |
| D1: a removed payment leaves what its contract paid | `ContractMoney` | `RemoveAnApprovedEntryTest.aRemovedPaymentLeavesWhatItsContractPaid` |
| D1, redix-api #193 G16: a removed movement leaves its table's total and keeps its table | `entries.ItemReportsOf`, `structure.RemoveTable` | `RemoveAnApprovedEntryTest.aRemovedMovementLeavesItsTablesTotalAndKeepsItsTable` |
| D1: the histories leave the removed entry's approval | `ApprovalHistory`, `AccountHistory` | `RemoveAnApprovedEntryTest.theHistoriesLeaveTheRemovedEntrysApproval` |
| D1: a removed entry is not offered to take an invoice | `entries.attachableBy` | `AttachASharedFileToARecordedEntryTest._10cADeductionACreditNoteAndARemovedEntryAreNotListedAndCannotTakeOne` |
| D2: a report issued before keeps the removed entry, and the next shows the difference | BR-26 | `RemoveAnApprovedEntryTest.aReportIssuedBeforeKeepsTheRemovedEntryAndTheNextShowsTheDifference` |
| D3: nothing is reversed any more | No route | `RemoveAnApprovedEntryTest.nothingIsReversedAnyMore` |
| D5: an entry reversed before reads as an ordinary approved entry: the release 1 baseline (00074) made its History line an approval, and the action Reverse is gone (findings row 437) | `00074_baseline.sql` | - |
| A description longer than 2,000 characters answers `invalidDescription`; one of 2,000 is kept (redix-api #129) | `entries.Describe`, `entries.DescriptionMaxLength` | `EditOrDeleteAnUnapprovedEntryTest.notesHoldTwoThousandCharactersAndChangeOnAnApprovedEntry`, `EditOrDeleteAnUnapprovedEntryTest.anApprovedEntryStaysAsTheServerKeepsIt` |

## On the web: Change and Fix (redix-api #166)

An entry the person may change shows Change in the details panel, Fix for a rejected one (`entries.Row.ChangeRefusal` empty, from `changeRefusal`: projectFinished, then `refusalOfChange`, then unknownTable for a kind the person may not record; the app shows the same code's words under its gray Edit, findings row 398). It opens Add entry's form in a tab of its own, filled with the entry as it stands (`entries.Typed`: its table, fields, columns, payment and supplier; its movement type, and its amount above zero, UC-013), drawn again as it changes as Add entry is. Saving goes through `entries.Change`: the checks the app's route makes, then every check a new entry passes. The app's route `PUT /projects/{id}/entries/{entryId}` calls `entries.Change` too, the one rule both doors run (findings row 292). Its pages are in `go-backend/web` (`addentry.go`, `addentry.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/changeEntry?entry={id}` | Change or Fix, filled with the entry; then drawn again with what was typed | `200` the tab's content; for an entry gone or one the person may not change, a line saying so |
| `POST /entry/{id}` | Saves the change, `submit=draft` or `submit=send` | `200` the form saying it was kept, the entry in the details panel; or as typed, saying why not; `404` for an entry the person does not see |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Change fills the form with the entry and saves through the app's rule (UC-033) | `entries.Typed`, `entries.Change` | `redixweb.EntriesTest.changeFillsTheFormWithAWaitingEntryAndSavingChangesItsAmount` |
| Change keeps the entry's supplier, picked though it is not among the twenty suppliers Add entry offers, so saving keeps it too | `suppliers.Search` | `redixweb.EntriesTest.changeKeepsTheEntrysSupplierThoughItIsNotAmongTheTwentySuppliersAddEntryOffers` |
| An approved entry is not changed (BR-11) | `entries.refusalOfChange` | `redixweb.EntriesTest.anApprovedEntrysChangeStaysGraySayingTheEntryIsApproved` |
| A rejected entry opens as Fix, its columns filled | `web.entryForm.title`, `entries.Typed` | `redixweb.EntriesTest.aRejectedEntrySaysWhyInItsPanelAndItsChangeReadsFixAndOpensTheFormWithItsAmount` |
| A failing database answers 500 and keeps nothing | `changes.Writer.Run` | - |
