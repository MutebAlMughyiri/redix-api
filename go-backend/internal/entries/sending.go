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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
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

// itemOf is the item entry went into, as known holds it: an expense's or a revenue's, or the project's capital item for a partner's money.
func itemOf(c changes.Change, entry store.Entry, known facts) (uuid.UUID, error) {
	itemID := known.expenses[entry.ID].ItemID
	if row, isRevenue := known.revenues[entry.ID]; isRevenue {
		itemID = row.ItemID
	}
	if entry.Kind != ledger.CapitalIn && entry.Kind != ledger.CapitalOut {
		return itemID, nil
	}
	return structure.CapitalItemOf(c.Ctx, c.Q, entry.ProjectID)
}

// missingOfEntry is the required columns the entry gives no value, among those of its item its kind is asked (EntriesEndpoints.MissingOfAsync): an
// expense's or revenue's item, or the project's capital item for a partner's money.
func missingOfEntry(c changes.Change, entry store.Entry) ([]string, error) {
	known, err := factsOf(c, []store.Entry{entry})
	if err != nil {
		return nil, err
	}
	itemID, err := itemOf(c, entry, known)
	if err != nil {
		return nil, err
	}
	columns, err := c.Q.ColumnsOfItem(c.Ctx, itemID)
	if err != nil {
		return nil, err
	}
	values := web.Ordered{}
	if err := values.UnmarshalJSON([]byte(entry.ColumnValues)); err != nil {
		return nil, err
	}
	return missingOf(entry.Description, values.Values, asked(columns, itemID, asksOf(entry.Kind))), nil
}
