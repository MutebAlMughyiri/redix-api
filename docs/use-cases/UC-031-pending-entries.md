[Documentation](../README.md) › [Use cases](../README.md) › UC-031

# UC-031: List pending entries with their invoices

**Purpose:** Finance's inbox of entries waiting for a decision.

**Who uses it:** whoever holds `SeeApprovals` reads what waits, and whoever holds `SeeApprovalHistory` what was decided (redix-api #208), which Finance does.

| Route | What it answers |
| --- | --- |
| `GET /projects/{id}/entries/pending?take=&before=&filter=&entry=&text=` | What waits, oldest first: its `number`, «رقم القيد» (FR-54, redix-api #128), its date, total, item, supplier, account, description and author, with its file when it has one. `filter` keeps the `purchases` or the `contractorPayments`, `entry` the one entry a notification opens, and `text` those whose number, table, supplier, author, account, description or amount holds it, through `entries.PendingKept`, the rule the web's Approvals calls too (redix-api #235 D7). A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `GET /projects/{id}/entries/pending/count` | `{ all, purchases, contractorPayments }`: how many of what waits that the caller sees each of Approvals' filters keeps, which the filter says beside its name, through `entries.PendingCountOf` (redix-api #235 D7) |
| `GET /projects/{id}/approvals/history` | What was decided, newest first, the caller's number of rows a page (redix-api #235 R9): each entry approved or rejected, by whom and when, a rejection with its reason; `kind`, `mine`, `text` and `before` as the other histories take them (the owner, 12 Nov 2026) |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| AC-18.1: oldest first, with the file when there is one | `entries.Routes.pending` | `ListPendingEntriesWithTheirInvoicesTest.theInboxIsOldestFirstWithTheFileWhenThereIsOne`, `ListPendingEntriesWithTheirInvoicesTest.aDraftAndWhatIsDecidedAreNotInTheInbox` |
| A draft and what is decided are not in it | `entries.Routes.pending` | `ListPendingEntriesWithTheirInvoicesTest.theInboxIsOldestFirstWithTheFileWhenThereIsOne`, `ListPendingEntriesWithTheirInvoicesTest.aDraftAndWhatIsDecidedAreNotInTheInbox` |
| AC-54.4 (redix-api #128): each row carries its entry's own «رقم القيد», never its place in the inbox | `entries.Routes.pending`, `entries.facts.pending` | `ListPendingEntriesWithTheirInvoicesTest.theInboxShowsTheEntrysOwnNumberNotItsPlaceInTheInbox` |
| Only whoever decides entries sees it | The `ApproveEntries` policy | `ListPendingEntriesWithTheirInvoicesTest.onlyWhoeverDecidesEntriesSeesTheInboxOrDecides` |
| The approval history lists each approval and rejection, newest first, by whom and when, a rejection with its reason (the owner, 12 Nov 2026) | `histories.Routes.approvalHistory` | `ApproveOrRejectEntriesTest.everyApprovalAndRejectionIsALineNewestFirstSayingWhoOnWhichItemAndForHowMuch` |
| A kind keeps the decisions on entries of that kind, and any other keeps every one | `histories.Routes.approvalHistory` | `ApproveOrRejectEntriesTest.aKindKeepsTheDecisionsOnEntriesOfThatKindAndAnythingElseKeepsEveryOne` |
| What was typed keeps the lines whose reason or amount holds it (redix-api #104) | `histories.Routes.approvalHistory` | `ApproveOrRejectEntriesTest.whatWasTypedKeepsTheLinesWhoseReasonOrAmountHoldsIt` |
| Another project's decisions are not in it, and whoever does not approve entries cannot read it | `histories.Routes.approvalHistory`, the `ApproveEntries` gate | `ApproveOrRejectEntriesTest.anotherProjectsDecisionsAreNotInItsApprovalHistory`, `ApproveOrRejectEntriesTest.whoeverDoesNotApproveEntriesCannotReadTheApprovalHistory` |
