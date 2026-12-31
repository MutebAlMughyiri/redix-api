// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
)

// Putting a file shared to REDIX on an entry (UC-039, BR-22, redix-app #115): any entry its person may handle, of any kind, an approved one too,
// beside the files it has; only the file goes on, and nothing else about the entry changes (redix-api #96, D15).

// attachableBy says whether caller may put a file on entry: any entry not removed and theirs to handle, whatever its amount's sign, so a partner's
// «سحب مبلغ» takes its transfer receipt (the owner, 27 Dec 2026, findings row 589).
func attachableBy(entry store.Entry, caller access.Caller) bool {
	return entry.Status != ledger.Removed && mayHandle(entry, caller)
}

// attachFile puts the file attachmentID on entry beside any it has, as its kind's file (D5), and changes nothing else (D15): notYourEntry (403)
// for one caller may not handle (BR-42), unknownAttachment (400), and invoiceAlreadyAttached (409) for a file already on an entry (BR-22).
func attachFile(c changes.Change, caller access.Caller, entry store.Entry, attachmentID uuid.UUID) error {
	if !mayHandle(entry, caller) {
		return changes.Refuse(http.StatusForbidden, "notYourEntry")
	}
	if _, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: attachmentID, ProjectID: c.ProjectID}); err != nil {
		return changes.Unknown(err, "unknownAttachment")
	}
	onAnother, err := fileOnAnotherEntry(c, attachmentID, uuid.Nil)
	if err != nil {
		return err
	}
	if onAnother {
		return changes.Refuse(http.StatusConflict, "invoiceAlreadyAttached")
	}
	role := entry.Kind.FileRole()
	return addDetail(c, "EntryAttachments", entry.ID, map[string]any{"AttachmentId": attachmentID, "Role": role}, func() error {
		return c.Q.AddEntryFile(c.Ctx, store.AddEntryFileParams{EntryID: entry.ID, AttachmentID: attachmentID, Role: role})
	})
}

// attachInvoiceRequest is the body POST /projects/{projectId}/entries/{entryId}/invoice reads (UC-039).
type attachInvoiceRequest struct {
	AttachmentID uuid.UUID `json:"attachmentId"`
}

// statusView is where an entry stands: what putting an invoice on it answers.
type statusView struct {
	ID              uuid.UUID     `json:"id"`
	Number          int64         `json:"number"`
	Status          ledger.Status `json:"status"`
	RejectionReason string        `json:"rejectionReason"`
}
