// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Facts holds what a list of a project's entries shows of each, read at once: the one owner of joining an entry to its names, its
// invoice, its file and what its account holds.
type Facts struct {
	// places is the table each entry is in, and whether outside its contract; tables and items are the project's, by their id.
	Places         map[uuid.UUID]store.EntryTable
	Tables         map[uuid.UUID]structure.Table
	Items          map[uuid.UUID]structure.Item
	Files          map[uuid.UUID][]store.EntryFilesOfRow
	Accounts       map[uuid.UUID]string
	PaymentMethods map[uuid.UUID]string
	suppliers      map[uuid.UUID]store.Supplier
	Authors        map[uuid.UUID]string
	balances       map[uuid.UUID]fixed.Number
	waitingOut     map[uuid.UUID]fixed.Number
	// accountOf, methodOf and supplierIDs are each entry's account, payment method and supplier; an entry without one is not there (R8).
	AccountOf   map[uuid.UUID]uuid.UUID
	methodOf    map[uuid.UUID]uuid.UUID
	supplierIDs map[uuid.UUID]uuid.UUID
}

// Given is entry as the request that would record it as it stands: every fact and value it keeps. The error is of values that are not JSON.
func (f Facts) Given(entry store.Entry) (Request, error) {
	given := Request{ID: entry.ID, ItemID: f.ItemOf(entry).ID, TableID: f.TableOf(entry).ID, Date: entry.EntryDate, Amount: max(entry.Amount, -entry.Amount), Movement: structure.MovementType(entry.Movement), AccountID: f.AccountOf[entry.ID],
		PaymentMethodID: f.methodOf[entry.ID], Description: entry.Description, AttachmentID: f.FileOf(entry).AttachmentID,
		SupplierID: f.supplierIDs[entry.ID], IsOutsideContract: f.Places[entry.ID].IsOutsideContract}
	return given, given.ColumnValues.UnmarshalJSON([]byte(entry.ColumnValues))
}

// TableOf is the table entry is in.
func (f Facts) TableOf(entry store.Entry) structure.Table {
	return f.Tables[f.Places[entry.ID].TableID]
}

// ItemOf is the item of the table entry is in.
func (f Facts) ItemOf(entry store.Entry) structure.Item { return f.Items[f.TableOf(entry).ItemID] }

// TableNameOf is entry as every list names it, by the table it is in (redix-api #193 R38).
func (f Facts) TableNameOf(entry store.Entry) string {
	return f.tableName(f.Places[entry.ID].TableID)
}

// tableName is the table tableID as every list names it (redix-api #193 R38).
func (f Facts) tableName(tableID uuid.UUID) string {
	table := f.Tables[tableID]
	return structure.TableName(table.Title, f.Items[table.ItemID].Name)
}

// SupplierOf is the entry's supplier; an empty one when it has none, as a contract's payment (redix-api #197).
func (f Facts) SupplierOf(entry store.Entry) store.Supplier {
	return f.suppliers[f.supplierIDs[entry.ID]]
}

// accountWaitingOf is what waits to leave the entry's account: every entry taking money out of it that waits for approval, and the entry itself
// while it is a draft (the owner, 10 Nov 2026). Asked only of an entry that names its account: one waiting for approval always does, the account
// being asked of every table (redix-api #196 R8).
func (f Facts) accountWaitingOf(entry store.Entry) fixed.Number {
	waiting := f.waitingOut[f.AccountOf[entry.ID]]
	if moved := entry.Kind.Signed(entry.Amount); entry.Status == ledger.Draft && moved < 0 {
		return waiting - moved
	}
	return waiting
}

// accountShortByOf is how much more what waits to leave the entry's account takes than it holds, for an entry taking money out not yet decided;
// nothing for any other (R5, R6, D4, D6).
func (f Facts) accountShortByOf(entry store.Entry) fixed.Number {
	takesOut := entry.Kind.Signed(entry.Amount) < 0
	if _, moves := f.AccountOf[entry.ID]; !moves || !takesOut || (entry.Status != ledger.Draft && entry.Status != ledger.PendingApproval) {
		return 0
	}
	short := f.accountWaitingOf(entry) - f.balances[f.AccountOf[entry.ID]]
	if short > 0 {
		return short
	}
	return 0
}

// FileOf is entry's own file, its oldest (redix-app #115); none for an entry without one.
func (f Facts) FileOf(entry store.Entry) store.EntryFilesOfRow {
	if files := f.Files[entry.ID]; len(files) > 0 {
		return files[0]
	}
	return store.EntryFilesOfRow{}
}

// TableSeen says whether held sees entryID's table in projectID (#106 R9, BR-31).
func (f Facts) TableSeen(held access.Access, projectID, entryID uuid.UUID) bool {
	return held.Sees(projectID, f.Places[entryID].TableID)
}
