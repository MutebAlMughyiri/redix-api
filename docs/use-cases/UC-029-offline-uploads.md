[Documentation](../README.md) › [Use cases](../README.md) › UC-029

# UC-029: Accept offline uploads exactly once

**Purpose:** an entry saved on a phone with no network lands once, however many times the upload is cut and sent again.

**Who uses it:** the app, on its own.

| Route | What it answers |
| --- | --- |
| `POST /projects/{id}/entries`, for every table (redix-api #110) | An id its author already recorded in that project answers `200` with where the entry stands, and changes nothing; from anyone else `409 entryExists` |
| `POST /projects/{id}/attachments` | The same file from the same person in that project answers `200` with the one already kept |

| Rule | Enforced by | Proved by |
| --- | --- | --- |
| AC-16.3: an upload sent again does not repeat the entry, and answers `200` with the same `id`, `number`, `status` and `amount` as the first (redix-api #76 row 486) | `entries.Routes.record` | `RecordAPurchaseExpenseTest.anUploadSentAgainLandsOnceAndAnswersTheEntry`, `RecordAPurchaseExpenseTest.anIdSomeoneElseUsedIsRefusedAndTellsThemNothingOfIt`, `RecordAContractorPaymentTest.aPaymentSentAgainLandsOnce`, `AcceptOfflineUploadsExactlyOnceTest.aPaymentSentAgainLandsOnce` |
| Someone else's id is refused, and tells them nothing of it | `entries.Routes.record` | `RecordAPurchaseExpenseTest.anUploadSentAgainLandsOnceAndAnswersTheEntry`, `RecordAPurchaseExpenseTest.anIdSomeoneElseUsedIsRefusedAndTellsThemNothingOfIt` |
| A file sent again is kept once | `attachments.Routes.upload` | `StoreAnInvoiceOrReceiptAttachmentTest.aPictureOrAPdfIsKeptWithItsNameTypeSizeAndHash`, `StoreAnInvoiceOrReceiptAttachmentTest.theFileIsKeptOutsideTheDatabaseAndServedBackUnchanged` |
| Findings row 417: an entry the phone kept with no connection is entered when it was typed - its `enteredAt`, by the server's clock as the phone knew it - and «وقت الإدخال» says that moment; one sent with none, or with a moment later than its arrival, is entered when it arrives. The history's line says when it arrived either way, and a change never moves it | `entries.Request.enteredAt` | `AcceptOfflineUploadsExactlyOnceTest.anEntryKeptOfflineIsEnteredWhenItWasTypedAndTheHistorySaysWhenItArrived` |
