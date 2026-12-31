[Documentation](../README.md) › [Use cases](../README.md) › UC-032

# UC-032: Approve or reject entries

**Purpose:** decide on what waits, one at a time or many at once. Only what is approved counts (BR-10).

**Who uses it:** whoever holds `ApproveEntries` approves and whoever holds `RejectEntries` rejects, each its own permission (redix-api #208 R3), which Finance holds.

| Route | What it does |
| --- | --- |
| `POST /projects/{id}/entries/approve` | Approves the entries named, answering what was approved and what was not, with why |
| `POST /projects/{id}/entries/{entryId}/reject` | Rejects one, saying why, and returns it to who entered it; `400` `reasonRequired` for no reason, `invalidReason` for one over 500 characters (#107 R4) |

`entry_decisions` holds every step: sent, approved, rejected, with who did it, when and why.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Approving marks when, and it counts | `entries.Routes.approve` | `ApproveOrRejectEntriesTest.aRejectedEntryIsSentAgainAndCountsOnlyOnceApproved`, `ApproveOrRejectEntriesTest.anApprovedEntryCountsAndMarksWhenItWasApproved` |
| An account's balance moves only with what is approved | `accounts.Balances` | `ApproveOrRejectEntriesTest.anAccountsBalanceMovesOnlyWithWhatIsApproved` |
| AC-19.2: a bulk approval names every failure and approves the rest | `entries.Routes.approve` | `ApproveOrRejectEntriesTest.aBulkApprovalNamesEveryFailureAndApprovesTheRest`, `ApproveOrRejectEntriesTest.whatIsAlreadyDecidedCannotBeDecidedAgain` |
| An entry of another project is unknown here (BR-33) | `entries.Routes.approve` | `ApproveOrRejectEntriesTest.anEntryOfAnotherProjectIsUnknownHere` |
| AC-19.1: a rejection needs a reason, and returns to its author with it | `entries.Routes.reject`, `entries.Reject` | `ApproveOrRejectEntriesTest.aRejectionNeedsAReasonAndReturnsTheEntryToItsAuthorWithIt` |
| A rejected entry is sent again, and counts only once approved | `entries.Routes.submit` | `ApproveOrRejectEntriesTest.aRejectedEntryIsSentAgainAndCountsOnlyOnceApproved`, `ApproveOrRejectEntriesTest.anApprovedEntryCountsAndMarksWhenItWasApproved` |
| What is decided cannot be decided again | `entries.Routes.approve`, `entries.Routes.reject` | `ApproveOrRejectEntriesTest.aBulkApprovalNamesEveryFailureAndApprovesTheRest`, `ApproveOrRejectEntriesTest.whatIsAlreadyDecidedCannotBeDecidedAgain` |
| AC-44.1: approving the first expense on a pending supplier approves it too, and rejecting leaves it; the supplier is read from the entry's own rows (findings row 348) | `entries.Routes.approve`, `entries.approveItsSupplier`, `entries.supplierIDOf` | `ApproveOrRejectEntriesTest.approvingTheFirstExpenseOnAPendingSupplierApprovesItToo`, `ApproveOrRejectEntriesTest.approvingTheFirstExpenseOnAPendingSupplierApprovesItToo`, `ApproveOrRejectEntriesTest.rejectingItLeavesTheSupplierPending`, `ApproveOrRejectEntriesTest.twoExpensesOnAPendingSupplierApprovedTogetherApproveIt` |
| A credit note waits for its invoice, or goes with it. **Retired by redix-api #119:** a credit note is a plain minus row naming no bill, approved on its own (BR-18) | - | - |
| Each step is recorded, with who and why | the `entry_decisions` table, `history.Write` | `ApproveOrRejectEntriesTest.eachSendingAndDecisionIsRecordedWithWhoAndWhy`, `ApproveOrRejectEntriesTest.everyApprovalAndRejectionIsALineNewestFirstSayingWhoOnWhichItemAndForHowMuch`, `SubmitAnEntryForApprovalTest.sendingIsInTheHistoryAndARefusalIsNot` |
| FR-18: the inbox lists what waits for approval, oldest first, each with its file when it has one | `entries.PendingOf` | `ListPendingEntriesWithTheirInvoicesTest.theInboxIsOldestFirstWithTheFileWhenThereIsOne`, `ListPendingEntriesWithTheirInvoicesTest.aDraftAndWhatIsDecidedAreNotInTheInbox` |

## On the web: Approvals (redix-api #167)

The web's Approvals is the app's screen in the shell, its side-menu item left out for whoever does not approve entries. Its History opens the approval history from `histories.ApprovalHistoryOf`, the function `GET /projects/{id}/approvals/history` calls too. It lists what waits from `entries.PendingOf`, the function `GET /projects/{id}/entries/pending` calls too: All, Purchases and Contractor payments with their counts, a search, and each entry with its item and supplier, who entered it from which account, and an account that falls short saying so. Ticking entries shows Approve selected, which runs `entries.ApproveEach`; Select all, over the ticks, ticks or clears every entry shown, as the app's does (the owner, 25 Dec 2026); a row opens the entry in the details panel, where Approve and Reject stand. Reject asks the reason as the app's reason sheet does, with its four quick reasons, and runs `entries.Reject`, the rule `POST /projects/{id}/entries/{entryId}/reject` calls too. An entry decided from the panel leaves the list beside it. Its pages are in `go-backend/web` (`approvals.go`, `approvals.templ`; the panel in `entries.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/approvals?filter=&text=` | Approvals, filtered and searched | `200` the tab's content |
| `POST /approvals/approve` | Approves the ticked entries (`entry`, many) | `200` Approvals again, saying beside each entry not approved why; `403` without ApproveEntries or in a finished project |
| `GET /tab/approvalHistory?text=&kind=&by=` | The approval history, opened from Approvals' History, searched and narrowed by kind and person | `200` the tab's content |
| `GET /approval-history?before=&text=&kind=&by=` | The next page of the history, after the line `before`, asked by the mark under it as it scrolls into view (redix-api #235 R5) | `200` its lines, with the mark again while there is more; `404` without ApproveEntries |
| `GET /details/entry/{id}?asking=reject` | Reject's reason in the details panel | `200` the panel |
| `POST /entry/{id}/reject` | Rejects with the reason typed, or the quick reason chosen | `200` the panel, the row leaving Approvals; the reason asked again when there is none; `403` without ApproveEntries |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Approvals lists what waits that the person sees, filtered by kind and searched as the app's (AC-18.1) | `entries.PendingOf`, `entries.PendingKept`, `entries.PendingCounted` | `redixweb.ApprovalsTest.approvalsListsWhatWaitsAndAFilterNarrowsIt` |
| Scrolling to the end adds the page after the last entry shown, with no Show more button (redix-api #235 R5) | `web/approvals.site.approvalsNext`, `web/shell.NextPageMark` | `redixweb.ApprovalsTest.scrollingToTheEndOfApprovalsAddsTheEntriesAfterTheLastOneShownAndTheMarkGoesOnceNoneIsLeft` |
| Approve selected approves the ticked entries, each on its own (FR-19, AC-19.2) | `entries.ApproveEach` | `redixweb.ApprovalsTest.approveSelectedApprovesTheTickedEntryAndItLeavesTheList` |
| Select all ticks every entry shown, the pages loaded so far, and clears them again (the owner, 25 Dec 2026; redix-api #235 D7) | `web/approvals.approvalsList`; the app's `ApprovalsScreen` | `redixweb.ApprovalsTest.selectAllTicksEveryEntryShownAndClearsThemAgain`; the app's Patrol `approve_entries_test.dart`: the owner, 25 Dec 2026 |
| Reject needs a reason, typed or quick; the entry returns to who entered it and leaves Approvals (AC-19.1) | `entries.Reject` | `redixweb.ApprovalsTest.rejectWithAQuickReasonSendsTheEntryBackAndItLeavesApprovals`, `redixweb.AddEntryTest.rejectingAnEntryWithNoReasonIsRefusedWithItsWords` |
| Approvals stands gray in the side menu for whoever may not see approvals, saying it needs «يرى الاعتمادات», and Approve selected stands gray for whoever may not approve, its action refused (redix-api #208 R1, the owner, 9 Dec 2026) | `web/shell.Page.TabRefusal`, `web/entries.panelActions` | `redixweb.WorkInTheShellTest.everySideMenuItemAPersonMayNotOpenIsGrayWithThePermissionItNeeds`, `redixweb.WorkInTheShellTest.everyControlOfAPageAPersonMayNotUseIsGrayWithThePermissionItNeeds` |
| A failing database answers 500 and keeps nothing | `changes.Writer.Run` | - |
| The approval history tells each decision as the app's line does - what on which entry, a rejection's reason, who and when in the project's time - searched and narrowed by kind and person (the owner, 12 Nov 2026) | `histories.ApprovalHistoryOf` | `redixweb.ApprovalsTest.theApprovalHistoryTellsWhatWasApprovedAndByWhom` |
| Scrolling to the end adds the next page after the last line, with no Show more button (redix-api #235 R5) | `web/histories.history.more`, `web/shell.NextPageMark`, by the person's number of rows (redix-api #235 R9) | - |
| The history's button on Approvals stands gray for whoever may not see the approval history, saying it needs «يرى سجل الاعتمادات» (redix-api #208 R1); a failing database answers 500 | `web/shell.Page.TabRefusal` | `redixweb.WorkInTheShellTest.everyControlOfAPageAPersonMayNotUseIsGrayWithThePermissionItNeeds` |
