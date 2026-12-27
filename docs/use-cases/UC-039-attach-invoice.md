[Documentation](../README.md) › [Use cases](../README.md) › UC-039

# UC-039: Attach a shared file to a recorded entry

**Purpose:** put a file that arrived later, shared to REDIX, on an entry already recorded: any entry its person may handle, of any kind, an approved one too, beside the files it has (redix-app #115).

**Who uses it:** whoever holds `AttachInvoices`, on the entries they may handle (`entries.mayHandle`): their own, and with `ManageAnyEntry` anyone's but a draft (BR-42).

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/entries?attachable=true&text=&...` | The entries list (UC-028) kept to those the caller may put a file on, with its search, a page at a time: what the share screen lists (D6) |
| `POST /projects/{id}/entries/{entryId}/invoice` with `{ attachmentId }` | Puts the file on it, beside any it has |
| `GET /projects/{id}/entries/{entryId}` | The entry (UC-028) with every file it holds under `attachments`, the oldest first, each with its role, name, type and when it was sent, which its page lists (R9, D7) |

An entry can take a file when it was not removed (redix-api #119), whatever its kind, its amount's sign and whether it has files already (D1, D5), so a partner's «سحب مبلغ» takes its transfer receipt (the owner, 27 Dec 2026, findings row 589); `entries.attachableBy` answers it, with `entries.mayHandle`, for the list and for attaching alike (D2, findings row 198). The file is what the entry's table names its file (`ledger.Kind.FileRole`, D5): an invoice for a purchase, a receipt for a contract's payment, anything else for revenue, and anything else for a table the project no longer offers; the app names each by its word, `entries.fileInvoice`, `entries.fileReceipt` and `entries.fileOther`, whose words the seed carries (the release 1 baseline (00074)). Attaching puts only the file on it and writes it in the History table (redix-api #96, D15): its figures and its status stay as they were, an approved one included, and nobody is asked again.

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| AC-49.7, D5: every kind is listed, with or without a file | `entries.attachableBy`, `entries.Routes.list` | `AttachASharedFileToARecordedEntryTest._10cD5EveryKindThatPaysSomethingIsListedWithOrWithoutAFile`, `AttachASharedFileToARecordedEntryTest.eachFileTakesItsTablesRole` |
| An entry whose amount is minus, a partner's «سحب مبلغ» among them, is listed and takes a file (findings row 589) | `entries.attachableBy`, `entries.Routes.attach` | `AttachASharedFileToARecordedEntryTest.anEntryWhoseAmountIsMinusAPartnersWithdrawalAmongThemIsListedAndTakesAFile` |
| A removed entry is not listed and cannot take one: not found, as on every route of an entry (redix-api #119) | `entries.attachableBy`, `entries.Routes.entry` | `AttachASharedFileToARecordedEntryTest.aRemovedEntryIsNotListedAndCannotTakeOne` |
| AC-49.9, R7, R8: a person lists and attaches to their own; with `ManageAnyEntry` others' too, never their drafts; the list and the attach agree | `entries.mayHandle`, `entries.Routes.attach` | `AttachASharedFileToARecordedEntryTest._10fFieldListsAndAttachesToTheirOwnAlone`, `AttachASharedFileToARecordedEntryTest._10fWhoeverManagesAnyEntryListsAndAttachesToOthersButNeverToTheirDrafts` |
| AC-49.5, R10, D15: a file goes on an approved entry, its figures stay, and a History line is written | `entries.Routes.attach` | `AttachASharedFileToARecordedEntryTest.aWaitingEntryStaysWaitingAndADraftStaysADraft`, `AttachASharedFileToARecordedEntryTest.anApprovedEntryStaysApprovedAndNobodyIsAskedAgain`, `AttachASharedFileToARecordedEntryTest._10aR10AFileGoesOnAnApprovedEntryItsFiguresStayAndAHistoryLineIsWritten` |
| AC-49.8, R5, D1: an entry with a file is listed, and keeps both after the attach | `entries.attachableBy`, `Attach` | `AttachASharedFileToARecordedEntryTest._10eR5AnEntryWithAFileIsListedAndKeepsBothFilesAfterTheAttach`, `AttachASharedFileToARecordedEntryTest._10gR9TheEntrysPageCarriesEveryFileItHoldsTheOldestFirstEachWithItsRoleNameTypeAndDate` |
| AC-49.10, R9: the entry's own route carries every file it holds, the oldest first, each with its role, name, type and date | `entries.facts.view`, `entries.fileView` | `AttachASharedFileToARecordedEntryTest._10eR5AnEntryWithAFileIsListedAndKeepsBothFilesAfterTheAttach`, `AttachASharedFileToARecordedEntryTest._10gR9TheEntrysPageCarriesEveryFileItHoldsTheOldestFirstEachWithItsRoleNameTypeAndDate` |
| AC-49.10: an entry with no file carries none, and none of another entry's | `entries.facts.view` | `AttachASharedFileToARecordedEntryTest._10gAnEntryWithNoFileCarriesNoneAndNoOtherEntrysFile` |
| D5: each file takes its table's role | `ledger.Kind.FileRole` | `AttachASharedFileToARecordedEntryTest._10cD5EveryKindThatPaysSomethingIsListedWithOrWithoutAFile`, `AttachASharedFileToARecordedEntryTest.eachFileTakesItsTablesRole` |
| D15: every entry keeps its status, and nobody is asked again | `entries.Routes.attach` | `AttachASharedFileToARecordedEntryTest.aWaitingEntryStaysWaitingAndADraftStaysADraft`, `AttachASharedFileToARecordedEntryTest.anApprovedEntryStaysApprovedAndNobodyIsAskedAgain`, `AttachASharedFileToARecordedEntryTest._10aR10AFileGoesOnAnApprovedEntryItsFiguresStayAndAHistoryLineIsWritten` |
| G1, BR-22: a file already on an entry is refused, the same entry too | `entries.fileOnAnotherEntry` | `AttachASharedFileToARecordedEntryTest.aFileAlreadyOnAnEntryIsRefused`, `AttachASharedFileToARecordedEntryTest.aFileOfNoSuchAttachmentIsRefused` |
| A file of no such attachment is refused | `entries.Routes.attach` | `AttachASharedFileToARecordedEntryTest.aFileAlreadyOnAnEntryIsRefused`, `AttachASharedFileToARecordedEntryTest.aFileOfNoSuchAttachmentIsRefused` |

The invoice QR is gone (the owner, 23 Nov 2026, findings row 303): the share screen no longer reads a shared bill's QR code to pin the entries it
matches (AC-49.2) or say how its amount and supplier differ (AC-49.3), and `GET /projects/{id}/entries/attachable` is removed with it. A shared
file is put on an entry found in the list and its search.
