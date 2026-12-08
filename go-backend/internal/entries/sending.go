// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"errors"
	"net/http"
	"strings"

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

// missingOfEntry is the required columns the entry gives nothing, among those that its table asks now (EntriesEndpoints.MissingOfAsync).
func missingOfEntry(c changes.Change, entry store.Entry) ([]string, error) {
	known, err := factsOf(c, []store.Entry{entry})
	if err != nil {
		return nil, err
	}
	columns, err := askedOf(c, entry, known)
	typed, givenErr := known.given(entry)
	return missingOf(typed, columns), errors.Join(err, givenErr)
}

// describeEntry gives the entry entryID the description typed, allowed even once it is approved (AC-50.2, BR-11): notYourEntry (403) for one
// the caller may not handle, invalidDescription (400). The entry is read inside the change, so an approval made meanwhile is kept. Its line is
// written even when nothing changed, as .NET's AddHistory wrote it.
func describeEntry(c changes.Change, caller access.Caller, entryID uuid.UUID, typed string) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	if !mayHandle(entry, caller) {
		return changes.Refuse(http.StatusForbidden, "notYourEntry")
	}
	after := entry
	after.Description = strings.TrimSpace(typed)
	if tooLong(after.Description, DescriptionMaxLength) {
		return changes.Refuse(http.StatusBadRequest, "invalidDescription")
	}
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	return c.Record(history.Update, "Entries", entry.ID, was, is)
}
