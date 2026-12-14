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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/google/uuid"
)

// Removing an entry, deleting a draft, and restoring a removed one (redix-api #119, #148).

// forbidden is the refusal of an entry the caller sees but may not take away: 403 with no code, as the gate refuses a permission.
var forbidden = changes.Refusal{Status: http.StatusForbidden}

// Remove takes the entry entryID of c's project away as caller, as delete answers it (UC-033): the rule both doors call (redix-api #166). An
// approved one is removed softly for whoever removes approved entries (redix-api #119); any other goes with all it holds for whoever deletes
// entries, with the refusals of a change; 403 without the permission the entry asks for; changes.NotFound for one caller does not see.
func Remove(c changes.Change, caller access.Caller, entryID uuid.UUID) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	if err := refusalOfRemove(entry, caller); err != nil {
		return err
	}
	if entry.Status == ledger.Approved {
		return setStatus(c, entry, ledger.Removed, history.Delete)
	}
	return Delete(c, entry)
}

// removedWith is the permission taking entry away asks: RemoveApprovedEntries for an approved one (redix-api #119), DeleteEntries for any other.
func removedWith(entry store.Entry) access.Permission {
	if entry.Status == ledger.Approved {
		return access.RemoveApprovedEntries
	}
	return access.DeleteEntries
}

// refusalOfRemove is why caller may not take entry away, nil when they may: an approved one needs RemoveApprovedEntries (redix-api #119), any
// other DeleteEntries and the entry's own rule allowing a change (BR-42). Remove refuses by it, and a row says by it whether it is removable,
// for the web's panel to ask rather than decide again (findings row 376).
func refusalOfRemove(entry store.Entry, caller access.Caller) error {
	if !caller.Access.Holds(entry.ProjectID, removedWith(entry)) {
		return forbidden
	}
	if entry.Status == ledger.Approved {
		return nil
	}
	if status, code := refusalOfChange(entry, caller); code != "" {
		return changes.Refuse(status, code)
	}
	return nil
}

// Delete removes an entry never approved, with all it holds - its rows, its files, its decisions and what anyone was told of it - History keeping
// what it held: the one way an entry goes.
func Delete(c changes.Change, entry store.Entry) error {
	files, err := filesOf(c, entry.ID)
	if err != nil {
		return err
	}
	if err := removeRows(c, entry.ID, files); err != nil {
		return err
	}
	if err := c.Q.RemoveDecisions(c.Ctx, entry.ID); err != nil {
		return err
	}
	if err := notifications.ForgetEntry(c.Ctx, c.Q, entry.ID); err != nil {
		return err
	}
	if err := c.Q.RemoveEntry(c.Ctx, entry.ID); err != nil {
		return err
	}
	return c.Record(history.Delete, "Entries", entry.ID, fields(entry), nil)
}

// setStatus moves entry to status with its line of action.
func setStatus(c changes.Change, entry store.Entry, status ledger.Status, action history.Action) error {
	after := entry
	after.Status = status
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	return c.Record(action, "Entries", entry.ID, was, is)
}
