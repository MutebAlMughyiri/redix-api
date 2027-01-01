// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"errors"

	"context"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// FactsOf reads the facts of entries with the project's names (#87): all a view of them shows but what their accounts hold and what waits to
// leave them, which only the lists and the pending show, through sharedFactsOf (redix-api #160 B5).
func FactsOf(c changes.Change, entries []store.Entry) (Facts, error) {
	f, err := NamesOf(c)
	if err != nil {
		return f, err
	}
	return f, f.ReadEntries(c, entries)
}

// FactsIn is FactsOf over items, the project's as the caller read them, rather than reading them again (redix-api #240 Q2).
func FactsIn(c changes.Change, items []structure.Item, entries []store.Entry) (Facts, error) {
	f, err := namesIn(c, items)
	if err != nil {
		return f, err
	}
	return f, f.ReadEntries(c, entries)
}

// sharedFactsOf reads what the lists and the pending show beside each entry's own facts: the project's names, its accounts' balances, and the
// money waiting to leave each account, each a sum the database makes (redix-api #232). A list reads it once, then each batch's own (#87).
func sharedFactsOf(c changes.Change) (Facts, error) {
	f, err := NamesOf(c)
	if err != nil {
		return f, err
	}
	unseen := c.Access.Unseen(c.ProjectID)
	if f.balances, err = accounts.Balances(c.Ctx, c.Q, c.ProjectID, unseen); err != nil {
		return f, err
	}
	f.waitingOut, err = accounts.WaitingOut(c.Ctx, c.Q, c.ProjectID, unseen)
	return f, err
}

// NamesOf reads the names an entry's facts give - the project's items and tables, accounts, payment methods and suppliers,
// and every person's - with no money and no entry's own facts yet: what a history screen reads once, then the entries of each batch (#87).
func NamesOf(c changes.Change) (Facts, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID, c.Language)
	if err != nil {
		return Facts{}, err
	}
	return namesIn(c, items)
}

// namesIn is the names NamesOf reads, the project's items given.
func namesIn(c changes.Change, items []structure.Item) (Facts, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	f, err := itemsAndSuppliersOf(c, items)
	if err != nil {
		return f, err
	}
	accountRows, err := q.AccountsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range accountRows {
		f.Accounts[row.ID] = row.Name
	}
	methods, err := q.PaymentMethodsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range methods {
		f.PaymentMethods[row.ID] = row.Name
	}
	f.Authors, err = PeopleNames(ctx, q)
	return f, err
}

// itemsAndSuppliersOf is the project's items with their tables, and its suppliers read: the names every reader of an entry's facts needs.
func itemsAndSuppliersOf(c changes.Change, items []structure.Item) (Facts, error) {
	f := linkedFacts()
	f.Places, f.Files = map[uuid.UUID]store.EntryTable{}, map[uuid.UUID][]store.EntryFilesOfRow{}
	f.Tables, f.Items = map[uuid.UUID]structure.Table{}, map[uuid.UUID]structure.Item{}
	f.Accounts, f.PaymentMethods, f.suppliers = map[uuid.UUID]string{}, map[uuid.UUID]string{}, map[uuid.UUID]store.Supplier{}
	for _, item := range items {
		f.Items[item.ID] = item
		for _, table := range item.Tables {
			f.Tables[table.ID] = table
		}
	}
	suppliers, err := c.Q.ProjectSuppliers(c.Ctx, c.ProjectID)
	for _, row := range suppliers {
		f.suppliers[row.ID] = row
	}
	return f, err
}

// SupplierFactsOf reads what a statement of entries prints beside each - its item, its supplier and its files - and none of the accounts, payment
// methods or people the other facts carry: the VAT statement's (redix-api #240 S3).
func SupplierFactsOf(c changes.Change, entries []store.Entry) (Facts, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, c.ProjectID, c.Language)
	if err != nil {
		return Facts{}, err
	}
	f, err := itemsAndSuppliersOf(c, items)
	if err != nil {
		return f, err
	}
	named := EntriesNamed(entries)
	if err := f.readPlaces(c, entries, named); err != nil {
		return f, err
	}
	return f, f.readSuppliers(c, named)
}

// ReadEntries adds to f the own facts of entries - their tables, their links and files - named in one JSON list (#87). An entry read again
// is read whole again.
func (f Facts) ReadEntries(c changes.Change, entries []store.Entry) error {
	named := EntriesNamed(entries)
	if err := f.readPlaces(c, entries, named); err != nil {
		return err
	}
	return f.readLinks(c, named)
}

// readPlaces adds to f the table and the files of each of entries, named in one JSON list; an entry read again has its files read whole again.
func (f Facts) readPlaces(c changes.Change, entries []store.Entry, named string) error {
	for _, entry := range entries {
		delete(f.Files, entry.ID)
	}
	tables, err := c.Q.EntryTablesOf(c.Ctx, named)
	if err != nil {
		return err
	}
	for _, row := range tables {
		f.Places[row.EntryID] = row
	}
	files, err := c.Q.EntryFilesOf(c.Ctx, named)
	for _, row := range files {
		f.Files[row.EntryID] = append(f.Files[row.EntryID], row)
	}
	return err
}

// linkedFacts is facts holding no account, method or supplier yet.
func linkedFacts() Facts {
	return Facts{AccountOf: map[uuid.UUID]uuid.UUID{}, methodOf: map[uuid.UUID]uuid.UUID{}, supplierIDs: map[uuid.UUID]uuid.UUID{}}
}

// readLinks adds to f the account, payment method and supplier of the entries named, one JSON list of ids.
func (f Facts) readLinks(c changes.Change, named string) error {
	accountLinks, err := c.Q.EntryAccountsOf(c.Ctx, named)
	methodLinks, methodsErr := c.Q.EntryPaymentMethodsOf(c.Ctx, named)
	for _, row := range accountLinks {
		f.AccountOf[row.EntryID] = row.AccountID
	}
	for _, row := range methodLinks {
		f.methodOf[row.EntryID] = row.PaymentMethodID
	}
	return errors.Join(err, methodsErr, f.readSuppliers(c, named))
}

// readSuppliers adds to f the supplier of the entries named, one JSON list of ids.
func (f Facts) readSuppliers(c changes.Change, named string) error {
	links, err := c.Q.EntrySuppliersOf(c.Ctx, named)
	for _, row := range links {
		f.supplierIDs[row.EntryID] = row.SupplierID
	}
	return err
}

// EntriesNamed is the ids of entries as the JSON list the per-entry queries read (#87).
func EntriesNamed(entries []store.Entry) string {
	ids := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return db.IDList(ids)
}

// PeopleNames is everyone's name by their id: an entry's author, and who did each line of «سجلي».
func PeopleNames(ctx context.Context, q *store.Queries) (map[uuid.UUID]string, error) {
	people, err := q.UserNames(ctx)
	names := make(map[uuid.UUID]string, len(people))
	for _, person := range people {
		names[person.ID] = person.DisplayName
	}
	return names, err
}
