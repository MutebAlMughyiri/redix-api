// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Putting a file shared to REDIX on an entry (UC-039, BR-22, redix-app #115): any entry its person may handle, of any kind, an approved one too,
// beside the files it has; only the file goes on, and nothing else about the entry changes (redix-api #96, D15).

// attachableBy says whether caller may put a file on entry: any entry not removed and theirs to handle, whatever its amount's sign, so a partner's
// «سحب مبلغ» takes its transfer receipt (the owner, 27 Dec 2026, findings row 589).
func attachableBy(entry store.Entry, caller access.Caller) bool {
	return entry.Status != ledger.Removed && mayHandle(entry, caller)
}

// attachInvoiceRequest is the body POST /projects/{projectId}/entries/{entryId}/invoice reads (UC-039).
type attachInvoiceRequest struct {
	AttachmentID uuid.UUID `json:"attachmentId"`
}

// attach puts the file on the entry beside any it has, as its kind's file (D5), and changes nothing else (D15): notYourEntry (403) for one the
// caller may not handle (BR-42), unknownAttachment (400), and invoiceAlreadyAttached (409) for a file already on an entry (BR-22). A removed
// entry is not found (404), as on every route of an entry (redix-api #119).
func (s Routes) attach(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed attachInvoiceRequest
	if !web.Read(w, r, &typed) {
		return
	}
	entry, found := s.entry(w, r, caller)
	if !found {
		return
	}
	if !mayHandle(entry, caller) {
		problem.Refuse(w, r, http.StatusForbidden, "notYourEntry")
		return
	}
	attached := s.writer.Write(w, r, caller, func(c changes.Change) error {
		if _, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: typed.AttachmentID, ProjectID: c.ProjectID}); err != nil {
			return changes.Unknown(err, "unknownAttachment")
		}
		onAnother, err := fileOnAnotherEntry(c, typed.AttachmentID, uuid.Nil)
		if err != nil {
			return err
		}
		if onAnother {
			return changes.Refuse(http.StatusConflict, "invoiceAlreadyAttached")
		}
		role := entry.Kind.FileRole()
		return addDetail(c, "EntryAttachments", entry.ID, map[string]any{"AttachmentId": typed.AttachmentID, "Role": role},
			func() error {
				return c.Q.AddEntryFile(c.Ctx, store.AddEntryFileParams{EntryID: entry.ID, AttachmentID: typed.AttachmentID, Role: role})
			})
	})
	if attached {
		web.JSON(w, r, http.StatusOK, statusView{ID: entry.ID, Number: entry.Number, Status: entry.Status})
	}
}

// statusView is where an entry stands: what putting an invoice on it answers.
type statusView struct {
	ID              uuid.UUID     `json:"id"`
	Number          int64         `json:"number"`
	Status          ledger.Status `json:"status"`
	RejectionReason string        `json:"rejectionReason"`
}
