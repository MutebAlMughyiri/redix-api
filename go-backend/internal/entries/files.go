// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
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

// statusView is where an entry stands: what putting an invoice on it answers.
type statusView struct {
	ID              uuid.UUID     `json:"id"`
	Number          int64         `json:"number"`
	Status          ledger.Status `json:"status"`
	RejectionReason string        `json:"rejectionReason"`
}
