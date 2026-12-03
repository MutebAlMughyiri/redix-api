// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/google/uuid"
)

// Sending a draft for approval (BR-42, redix-api #148).

// Submit sends the entry entryID of c's project for approval as caller, as submit answers it (UC-028): the rule both doors call (redix-api
// #166). It refuses notYourEntry (403), entryNotSubmittable (409) and entryIncomplete (400) as submit describes, and changes.NotFound for an
// entry caller does not see.
func Submit(c changes.Change, caller access.Caller, entryID uuid.UUID) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	if !mayHandle(entry, caller) {
		return changes.Refuse(http.StatusForbidden, "notYourEntry")
	}
	if entry.Status != ledger.Draft && entry.Status != ledger.Rejected {
		return changes.Refuse(http.StatusConflict, "entryNotSubmittable")
	}
	missing, err := missingOfEntry(c, entry)
	if err != nil {
		return err
	}
	if len(missing) > 0 {
		return changes.RefuseOver(http.StatusBadRequest, "entryIncomplete", "missing", missing)
	}
	after := entry
	after.Status = ledger.PendingApproval
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	if err := c.Record(history.Submit, "Entries", entry.ID, was, is); err != nil {
		return err
	}
	return sendOff(c, after, true)
}

// missingOfEntry is the required columns the entry gives nothing, among those its kind is asked in its item now (EntriesEndpoints.MissingOfAsync).
func missingOfEntry(c changes.Change, entry store.Entry) ([]string, error) {
	known, err := factsOf(c, []store.Entry{entry})
	if err != nil {
		return nil, err
	}
	_, columns, err := askedOf(c, entry, known)
	if err != nil {
		return nil, err
	}
	typed, err := known.given(entry)
	return missingOf(typed, columns), err
}
