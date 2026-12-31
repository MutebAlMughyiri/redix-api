[Documentation](../README.md) › [Use cases](../README.md) › UC-064

# UC-064: Keep a project's documents

**Purpose:** keep a project's documents, each under a name and, if wanted, in a group, and hand them to everyone who works on it.

**Who uses it:** whoever holds `AddDocuments` keeps them and `DeleteDocuments` removes them (redix-api #208 R3); everyone who reads the project opens them.

| Route | What it does |
| --- | --- |
| `GET /projects/{id}/documents?take=&before=&text=` | The documents: those in no group first, then each group in order, newest first in each; `text` keeps those whose name, group or file's name holds it, through `documents.Searched`, the rule the web's Documents calls too (redix-api #235 D7). A page at a time, `take` of them as `paging.Paging.TakeOf` bounds it, the caller's number of rows when none is sent (R9) and 50 at most, after the row `before` names (redix-api #235 R1-R4); `409 listChanged` for a `before` the list no longer holds (D6) |
| `GET /projects/{id}/documents/groups` | The groups the project's documents are in, each once, in the list's order, whole: what Add document's group field offers, on the phone and on the web, through `documents.Groups` (redix-api #235 D4) |
| `POST /projects/{id}/documents` | Keeps a file, sent with its name and group, as a document of the project |
| `DELETE /projects/{id}/documents/{documentId}` | Takes a document off the list; its file stays |

A document is any file of at most 25 MB, kept in the attachment store outside the database and opened through `GET /projects/{id}/attachments/{attachmentId}` like any other file. A picture or a PDF is known by its first bytes; any other file is named by its extension, so the phone knows which app opens it. Only a document may be any file: the attachment route that entries, contracts and receipts use still keeps only pictures and PDFs.

Its group is a free name of at most 100 letters, empty for none. It only groups the list: no unit, report or other part of REDIX reads it.

These answers were decided with the owner on 7 November 2026 (redix-api 92 "Documents in place of المخططات: add one with a name and its file"), replacing the blueprints: no unit, any file type, an optional group; many documents per group, with no version history; a removed one leaves only the list, since no file is ever deleted (NFR-11).

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| The manager keeps documents; everyone reads them, those in no group first, then by group | `documents.Routes.add`, `List` | `KeepAProjectsDocumentsTest.theManagerKeepsDocumentsAndEveryoneReadsThemUngroupedFirstThenByGroup` |
| A document is any file, named by its extension, while an invoice stays a picture or a PDF | `attachments.Written.Keep`, `attachments.kindOf` | `KeepAProjectsDocumentsTest.aDocumentIsAnyFileNamedByItsExtensionWhileAnInvoiceStaysAPictureOrAPdf` |
| A document needs a name, a group of 100 letters at most and a file of 25 MB at most; one file may be kept as two documents (the owner, 24 Nov 2026, redix-api #107 D1: `documentAlreadyKept` dropped), and removing one leaves the other and the file | `documents.Routes.add` | `KeepAProjectsDocumentsTest.aDocumentNeedsANameAGroupOf100LettersAtMostAFileOf25MbAtMostAndOneFileMayBeKeptAsTwoDocuments`, `KeepAProjectsDocumentsTest.findings137ADocumentsRequestMayHoldAsMuchAsAFormSoAFileOver25MbIsAnsweredRatherThanCutOff`, `redixweb.DocumentsTest.addDocumentKeepsAPictureUnderItsNameAndGroupShowsItAndHandsItsFileOver`, `redixweb.DocumentsTest.removeIsAskedFirstAndAddDocumentWithoutAFileSaysToChooseOne` |
| Findings row 137: a file over 25 MB, up to the largest request the server reads (the config value `requestSizeMegabytes`, 30, UC-070), is answered `fileTooLarge` rather than cut off | `attachments.Written.Keep`, `config.RequestSize` | `KeepAProjectsDocumentsTest.aDocumentNeedsANameAGroupOf100LettersAtMostAFileOf25MbAtMostAndOneFileMayBeKeptAsTwoDocuments`, `KeepAProjectsDocumentsTest.findings137ADocumentsRequestMayHoldAsMuchAsAFormSoAFileOver25MbIsAnsweredRatherThanCutOff` (25 MB and one byte, answered), `KeepAProjectsDocumentsTest.findings137ADocumentsRequestMayHoldAsMuchAsAFormSoAFileOver25MbIsAnsweredRatherThanCutOff` (cmd/server) |
| Add document offers every group the project's documents are in, each once, whole, while the documents are read a page at a time (redix-api #235 D4) | `documents.Groups` | `PagedListsTest.addDocumentOffersEveryGroupWholeWhileTheDocumentsArePaged` |
| A removed document leaves the list; its file stays | `documents.Routes.remove` | `KeepAProjectsDocumentsTest.aRemovedDocumentLeavesTheListButItsFileStays` |
| redix-api #208 D5: a document's file is kept by whoever holds AddDocuments or AttachContractDocuments, refused 403 to anyone else | `attachments.keepsDocuments` | `KeepAProjectsDocumentsTest.aDocumentsFileIsKeptByWhoeverAddsDocumentsOrAttachesAContractsDocuments` |
| Findings row 698: a project's file is answered `Cache-Control: no-store`, and the web keeps no page in htmx's history, so nothing of a project stays in the browser after signing out | `web.SendFile`, `web/shell.htmxConfig` | `KeepAProjectsDocumentsTest.aProjectsFileIsSentForNoCacheToKeep` |

## On the web: Documents (redix-api #175 D3)

Documents is the app's screen in a tab of the side menu, for everyone who reads the project: the documents from `documents.ListOf`, the function `GET /projects/{id}/documents` answers, those in no group first, then each group under its heading, each with its name, its file's name and the day it was kept in the project's time zone; a search finding a name, a group or a file's name, as the app's. A document opens in the details panel, its picture shown when it is one, as the app's viewer shows it, and a PDF in the browser's own viewer in a small frame (the owner, 23 Nov 2026, findings row 305: the app hands a PDF to the phone's viewer); `GET /attachment/{id}` answers a JPEG, a PNG or a PDF for the page to show, and any other file only to keep, so a kept page or script never runs inside REDIX; with Download handing the file over under its own name, through `attachments.FileOf`, the rule `GET /projects/{id}/attachments/{attachmentId}` reads it with, and Remove, asked first as the app's swipe asks, through `documents.Remove`. Add document, gray without addDocuments or in a finished one, asks the name, the group with the groups already kept to choose from, and the file, as the app's dialog, and keeps it through `documents.Add`, the rule `POST /projects/{id}/documents` runs; a form with no file says to choose one, as the app's dialog does, and a refusal says why in the app's words. Its pages are in `go-backend/web` (`documents.go`, `documents.templ`).

| Page | Purpose | Answers |
| --- | --- | --- |
| `GET /tab/documents` | Documents, `text` its search | `200` the tab's content |
| `GET /details/document/{id}` | A document's panel, `asking=remove` asking first; `new` is Add document's form | `200` the panel; `404` for a document the project does not hold, or `new` without `AddDocuments` |
| `POST /document/new/add` | Keeps the form's `file` under its `name` and `group` | `200` the new document's panel saying it was saved, Documents beside it; or the form saying why not; `403` without `AddDocuments` |
| `POST /document/{id}/remove` | Takes the document off the list | `200` the panel closed, Documents beside it; or the panel saying why not; `403` without `DeleteDocuments`; `404` for a document the project does not hold |
| `GET /attachment/{id}` | A file the project keeps, under its own name | `200` the file; `404` for one of another project, the file of an entry or a contract in a table the person does not see (BR-31, findings row 496), or one whose file is not kept |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Documents lists the project's documents, those in no group first, then by group, and finds a name, a group or a file's name; a document's panel shows its picture or its PDF and hands its file over; Add document keeps a file under its name and group, refused as the app's; Remove asks first; whoever holds neither addDocuments nor deleteDocuments reads and downloads only, and a finished project keeps nothing (UC-064, AC-04.1) | `documents.ListOf`, `documents.Add`, `documents.Remove`, `attachments.FileOf` | `redixweb.DocumentsTest.addDocumentKeepsAPictureUnderItsNameAndGroupShowsItAndHandsItsFileOver`, `redixweb.DocumentsTest.removeIsAskedFirstAndAddDocumentWithoutAFileSaysToChooseOne` |
| Scrolling to the end adds the page after the last document shown, under the same group's heading, with no Show more button (redix-api #235 R5) | `web/documents.site.documentsNext`, `web/shell.NextPageMark` | `redixweb.DocumentsTest.scrollingToTheEndOfDocumentsAddsTheDocumentsAfterTheLastOneShownUnderTheSameGroupsHeadingAndTheMarkGoesOnceNoneIsLeft` |
| A file of an entry or a contract in a table the person does not see is not found at `/attachment/{id}`, as the API's route (BR-31, findings row 496) | `web/shell.Site.attachmentFile`, `attachments.FileOf` | `redixweb.AddEntryTest.anInvoiceOfATableAPersonNoLongerSeesIsNotFoundAtItsWebAddress` |
| The one rule for gzip both ways, web: a document's file compressed already, a PDF or a picture, is sent as it is whatever its size, and kept (the owner, 30 Dec 2026, redix-api #232) | `web/shell.gzipBodies` | `redixweb.DocumentsTest.aPdfOver1KbIsSentAsItIsAndKept` |
