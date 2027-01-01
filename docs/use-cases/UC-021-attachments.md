[Documentation](../README.md) › UC-021

# UC-021: Store an invoice or receipt attachment

**What it is for:** keeping every invoice picture or PDF safe, and serving it only to people with access to its project.
**Who uses it:** whoever holds `AttachInvoices` keeps an entry's file, and `AttachContractDocuments` a contract's (redix-api #208 R3). Everyone with access to the project reads it.
**Issue:** redix-api #39; the app side is redix-app #40.

## How it fits together

A file is sent first and answered with its id, and whatever needs it names that id: a contract here, and an entry from UC-022 "Record a purchase expense". So an attachment belongs to a project from the moment it is sent, in `Attachments.ProjectId`, and that one column answers who may read it (the database design's decision 22).

The file itself is kept outside the database, under the folder `environment.Settings.AttachmentsFolder`, set with the environment variable `REDIX_Attachments__Folder`, and by default in the local application data of the user running the API. It is never in the repo. Its path is made from the project's and the attachment's ids, so nothing a person typed reaches the disk. What a file is comes from its first bytes, never from what the sender says.

No route deletes or replaces a file, so it stays for the legal retention period (NFR-11). `Attachments.Sha256` shows a kept file is unchanged.

A contract's documents join here (UC-020 step 3): adding or amending a contract names `attachmentIds`, and each one stays once attached.

## Endpoints

| Route | Who | Does |
| --- | --- | --- |
| `POST /projects/{id}/attachments` | `AttachInvoices` | Keeps the multipart `file`, and answers it, an `attachments.view` |
| `POST /projects/{id}/attachments/document` | `ReadProject` at the route; then `AttachContractDocuments` or `AddDocuments`, the two forms it serves (`attachments.keepsDocuments`, redix-api #208 D5) | Keeps the multipart `file` of a document, of any kind, and answers it, an `attachments.view`; the same file from the same person answers the one already kept (200), a new one 201 |
| `GET /projects/{id}/attachments/{attachmentId}` | `ReadProject` | Serves the file; one of another project is not found, nor an entry's or a contract's file of a table the person does not see (BR-31) |
| `GET /files/{link}` | none: the signed link | Serves the file a workbook's «المرفق» cell links to, for 7 days from the workbook's download (`attachments.Links`, the owner, 16 Nov 2026); a link expired, changed or never made is not found |
| `POST /projects/{id}/contracts`, `PUT .../contracts/{contractId}` | `AddContracts` | Now also take `attachmentIds`; `GET .../contracts` answers each contract's `documents` |

## Tables

`Attachments` and `ContractAttachments`, as the database design has them, with `Attachments.ProjectId` added. `EntryAttachments` needs `Entries`, so it comes with UC-022.

## Rules

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| Findings row 341: a file kept by a change that is then refused - a later file of the same form too large, the rest of the change refused - is removed again with it, leaving nothing on disk; the file is written before the change, so a large one never holds every other change while the disk takes it (findings row 693) | `attachments.Write`, `attachments.Written.Keep`, `attachments.Written.Forget`, `changes.Change.Undone` | `redixweb.ContractsTest.aContractsFormWhoseSecondDocumentIsTooLargeLeavesNeitherFileOnDisk` |
| An image or a PDF is kept with its name, type, size and hash (FR-09) | `attachments.Written.Keep` | `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOrAPdfIsKeptWithItsNameTypeSizeAndHash`, `StoreAnInvoiceOrReceiptAttachmentTest.theFileIsKeptOutsideTheDatabaseAndServedBackUnchanged` |
| A file that is not an image or a PDF is refused | `attachments.Written.Keep` | `StoreAnInvoiceOrReceiptAttachmentTest.whatAFileIsComesFromItsBytesNotFromWhatTheSenderSays`, `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOf1MbOrMoreIsRefusedAndOneJustBelowIsKept`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileThatIsNotAPictureOrAPdfIsRefused` |
| A picture is under 1 MB (NFR-06) | `attachments.Written.Keep` | `StoreAnInvoiceOrReceiptAttachmentTest.whatAFileIsComesFromItsBytesNotFromWhatTheSenderSays`, `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOf1MbOrMoreIsRefusedAndOneJustBelowIsKept`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileThatIsNotAPictureOrAPdfIsRefused`; `StoreAnInvoiceOrReceiptAttachmentTest.whatAFileIsComesFromItsBytesNotFromWhatTheSenderSays`, `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOf1MbOrMoreIsRefusedAndOneJustBelowIsKept`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileThatIsNotAPictureOrAPdfIsRefused` |
| Files live outside the database, and come back unchanged | `attachments.Written.Keep`, `attachments.Routes.read` | `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOrAPdfIsKeptWithItsNameTypeSizeAndHash`, `StoreAnInvoiceOrReceiptAttachmentTest.theFileIsKeptOutsideTheDatabaseAndServedBackUnchanged` |
| A workbook's «المرفق» opens its entry's own file by a signed link, with no sign-in, and a row whose entry has no file holds none; an item's and a contract's links are made from the files their report read, a periodic report's from its entries' files read once (the owner, 16 Nov 2026, redix-api #171, #240 Q2) | `attachments.Links`, `reports.ItemReport.fileLinks`, `reports.PeriodicWorkbookOf` | `StoreAnInvoiceOrReceiptAttachmentTest.aSignedFileLinkOpensItsFileAndAChangedOrNeverMadeLinkIsNotFound`, `StoreAnInvoiceOrReceiptAttachmentTest.anItemsAndAContractsWorkbookOpenEachEntrysOwnFileFromItsRowAndARowWithoutAFileOpensNone` |
| A typed name never reaches the disk | `attachments.Written.Keep` | `StoreAnInvoiceOrReceiptAttachmentTest.aNameTheSenderChoseNeverReachesThePathOfTheFile` |
| Only people with access to the project read a file (BR-33) | The `ReadProject` policy, `attachments.Routes.read` | `StoreAnInvoiceOrReceiptAttachmentTest.someoneWithNoAccessToTheProjectCannotReadOrKeepAFile`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileOfAnotherProjectIsNotFoundEvenForSomeoneInBoth`, `StoreAnInvoiceOrReceiptAttachmentTest.whoeverAttachesInvoicesKeepsFiles`, `StoreAnInvoiceOrReceiptAttachmentTest.whoHoldsNoAttachInvoicesCannotKeepAFileButReadsIt`, `StoreAnInvoiceOrReceiptAttachmentTest.aFinishedProjectKeepsNoNewFileAndStillServesItsOwn` |
| The file of an entry or a contract follows its table: someone unticked from the table does not find it, nor its name in the web's Add entry or a refused contract form (BR-31, redix-api #106 R9, findings rows 496, 747) | `attachments.Seen`, which the API's and the web's file routes, Add entry and the contract form all read through | `ChooseTheTablesAPersonSeesTest.anUntickedTablesFilesAreNotFound`, `redixweb.AddEntryTest.addEntryAskedToCarryAnInvoiceOfATableThePersonNoLongerSeesNamesNoFile` |
| Field and Finance keep files; Reader and Project manager only read them | `ProjectPermission` rows | `StoreAnInvoiceOrReceiptAttachmentTest.someoneWithNoAccessToTheProjectCannotReadOrKeepAFile`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileOfAnotherProjectIsNotFoundEvenForSomeoneInBoth`, `StoreAnInvoiceOrReceiptAttachmentTest.whoeverAttachesInvoicesKeepsFiles`, `StoreAnInvoiceOrReceiptAttachmentTest.whoHoldsNoAttachInvoicesCannotKeepAFileButReadsIt`, `StoreAnInvoiceOrReceiptAttachmentTest.aFinishedProjectKeepsNoNewFileAndStillServesItsOwn` |
| A finished project keeps no new file and still serves its own (AC-04.1) | `access.Gate.Changes` | `StoreAnInvoiceOrReceiptAttachmentTest.someoneWithNoAccessToTheProjectCannotReadOrKeepAFile`, `StoreAnInvoiceOrReceiptAttachmentTest.aFileOfAnotherProjectIsNotFoundEvenForSomeoneInBoth`, `StoreAnInvoiceOrReceiptAttachmentTest.whoeverAttachesInvoicesKeepsFiles`, `StoreAnInvoiceOrReceiptAttachmentTest.whoHoldsNoAttachInvoicesCannotKeepAFileButReadsIt`, `StoreAnInvoiceOrReceiptAttachmentTest.aFinishedProjectKeepsNoNewFileAndStillServesItsOwn` |
| Keeping a file, and linking it to a contract, is in the History table with which file | `history.Write` | `StoreAnInvoiceOrReceiptAttachmentTest.aContractCarriesItsDocumentFromWhenItIsAdded`, `StoreAnInvoiceOrReceiptAttachmentTest.anAmendmentAddsADocumentAndKeepsThoseAlreadyCarried`, `StoreAnInvoiceOrReceiptAttachmentTest.aDocumentOfAnotherProjectIsRefusedOnAContract` |
| A contract carries its documents, each staying once attached, and only files of its project | `contracts.refusalOfDocuments`, `contracts.keep` | `StoreAnInvoiceOrReceiptAttachmentTest.aContractCarriesItsDocumentFromWhenItIsAdded`, `StoreAnInvoiceOrReceiptAttachmentTest.anAmendmentAddsADocumentAndKeepsThoseAlreadyCarried`, `StoreAnInvoiceOrReceiptAttachmentTest.aDocumentOfAnotherProjectIsRefusedOnAContract` |

## Not proved here

AC-N10, restoring a backup and finding entries, attachments and figures unchanged, needs a backup, and none exists yet: see the findings. The folder has to join the daily backup when one is set up (NFR-10).
