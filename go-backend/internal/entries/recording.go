// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// recordedWith is the permission an entry of kind is recorded with, which offers its tables (offered): RecordEntries for a purchase or a
// contractor payment, RecordRevenue for revenue (redix-api #208 R3) and for a sale, which was revenue until #229 (G7), RecordPartnersEquity for
// the partners' money, capital and payouts (redix-api #226 D9).
func recordedWith(kind ledger.Kind) access.Permission {
	return [...]access.Permission{ledger.Purchase: access.RecordEntries, ledger.ContractorPayment: access.RecordEntries, ledger.Revenue: access.RecordRevenue,
		ledger.PartnersEquity: access.RecordPartnersEquity, ledger.Distribution: access.RecordPartnersEquity, ledger.Sale: access.RecordRevenue}[kind]
}

// RecordedOn is the permission entering into a table on side needs, as recordedWith says of the kinds of its tables: why a report page's Add entry
// stands gray (redix-api #228).
func RecordedOn(side structure.Side) access.Permission {
	return [...]access.Permission{structure.Expenses: access.RecordEntries, structure.Revenue: access.RecordRevenue,
		structure.PartnersEquity: access.RecordPartnersEquity}[side]
}

// kept keeps typed as a new entry, or in place of existing, and is what its table answers for it: unknownTable (400)
// for a table the caller is not offered, then the refusals of refusal, naming the column.
func kept(c changes.Change, typed Request, existing store.Entry) (any, error) {
	t, err := tableOf(c, typed)
	if err != nil {
		return nil, err
	}
	entry, err := entryOf(c, projectFactsOf(c), typed, t, existing.ID)
	if err != nil {
		return nil, err
	}
	if existing.ID == uuid.Nil {
		entry, err = add(c, entry, typed, t, true)
	} else {
		entry, err = replace(c, existing, entry, typed, t)
	}
	if err != nil {
		return nil, err
	}
	return t.answer(c, typed, entry)
}

// recordOnce records typed as a new entry as kept does, once: the same id from whoever recorded it is retried, the entry they had recorded, so a
// retried upload lands once (AC-16.3, UC-029), asked inside the change so two at once cannot both record it; from anyone else entryExists (409),
// and an empty one invalidEntryId (400). retried is empty for an entry recorded now.
func recordOnce(c changes.Change, caller access.Caller, typed Request) (recorded any, retried recordedView, err error) {
	earlier, err := c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: typed.ID, ProjectID: c.ProjectID})
	switch {
	case err == nil && earlier.CreatedByUserID == caller.UserID:
		return nil, recordedViewOf(earlier), nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return nil, retried, err
	case typed.ID == uuid.Nil:
		return nil, retried, changes.Refuse(http.StatusBadRequest, "invalidEntryId")
	}
	exists, err := c.Q.EntryExists(c.Ctx, typed.ID)
	if err != nil {
		return nil, retried, err
	}
	if exists {
		return nil, retried, changes.Refuse(http.StatusConflict, "entryExists")
	}
	recorded, err = kept(c, typed, store.Entry{})
	return recorded, retried, err
}

// Record records typed as a new entry of the change's project through every check Add entry passes, sent for approval when typed.Submit:
// whoever decides entries is told unless tellDeciders is false, as a project file's load records them (redix-api #132 D7). Each refusal names
// its column under columnKey. The one way an entry is recorded, by hand or by a project file's load.
func Record(c changes.Change, typed Request, tellDeciders bool) (store.Entry, error) {
	recorder, err := RecorderOf(c)
	if err != nil {
		return store.Entry{}, err
	}
	return recorder.Record(typed, tellDeciders)
}

// Recorder records entries in c's project into the tables offered when it was made, and checks them against the project's facts, both read once
// for every entry it records - a project file's rows - rather than once each (findings row 348, redix-api #240). Neither changes while it records:
// a contract's money is read when an entry asks it.
type Recorder struct {
	c      changes.Change
	tables []table
	facts  projectFacts
}

// RecorderOf is a Recorder of c's change, the tables its actor is offered read now, the project's facts when an entry first asks them. The error
// is the database's.
func RecorderOf(c changes.Change) (Recorder, error) {
	tables, err := offered(c)
	return Recorder{c: c, tables: tables, facts: projectFactsOf(c)}, err
}

// Lines is the tables r read by their line and item, as Offered answers them.
func (r Recorder) Lines() []OfferedLine { return linesOf(r.tables) }

// Record records typed as Record does, among the tables r read.
func (r Recorder) Record(typed Request, tellDeciders bool) (store.Entry, error) {
	t, err := tableAmong(r.tables, typed)
	if err != nil {
		return store.Entry{}, err
	}
	entry, err := entryOf(r.c, r.facts, typed, t, uuid.Nil)
	if err != nil {
		return store.Entry{}, err
	}
	return add(r.c, entry, typed, t, tellDeciders)
}

// AskedColumns is the columns the table tableID of the item asks an entry, among the tables r read: unknownTable (400) for a table its actor is
// not offered.
func (r Recorder) AskedColumns(itemID, tableID uuid.UUID) ([]structure.Column, error) {
	t, err := tableAmong(r.tables, Request{ItemID: itemID, TableID: tableID})
	if err != nil {
		return nil, err
	}
	return t.columns, nil
}

// tableOf is the table typed goes into, among those the actor is offered: unknownTable (400) for any other.
func tableOf(c changes.Change, typed Request) (table, error) {
	tables, err := offered(c)
	if err != nil {
		return table{}, err
	}
	return tableAmong(tables, typed)
}

// tableAmong is the table of tables typed goes into: unknownTable (400) for one tables do not hold.
func tableAmong(tables []table, typed Request) (table, error) {
	at := slices.IndexFunc(tables, func(t table) bool { return t.item.ID == typed.ItemID && t.ID == typed.TableID })
	if at < 0 {
		return table{}, changes.Refuse(http.StatusBadRequest, "unknownTable")
	}
	return tables[at], nil
}

// entryOf is typed as an entry of t, refused as refusal says against the project's facts; editing is the entry it replaces, uuid.Nil for none.
func entryOf(c changes.Change, facts projectFacts, typed Request, t table, editing uuid.UUID) (store.Entry, error) {
	if err := refusal(c, facts, typed, t, editing); err != nil {
		return store.Entry{}, err
	}
	entry := store.Entry{ID: typed.ID, ProjectID: c.ProjectID, Kind: t.entryKind(), Status: ledger.Draft, EntryDate: typed.Date, Amount: typed.Counted(t.columns, paysOut(t.item)),
		Movement:    int64(typed.Movement),
		Description: typed.description(), ColumnValues: typed.kept().KeptText(), CreatedByUserID: c.Actor, CreatedAt: typed.enteredAt(c.Now),
		ApprovedAt: NotApproved}
	if typed.Submit {
		entry.Status = ledger.PendingApproval
	}
	return entry, nil
}
