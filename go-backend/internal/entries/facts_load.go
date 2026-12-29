// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"errors"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// factsOf reads the facts of entries with the project's names (#87): all a view of them shows but what their accounts hold and what waits to
// leave them, which only the lists and the pending show, through sharedFactsOf (redix-api #160 B5).
func factsOf(c changes.Change, entries []store.Entry) (facts, error) {
	f, err := namesOf(c)
	if err != nil {
		return f, err
	}
	return f, f.readEntries(c, entries)
}

// sharedFactsOf reads what the lists and the pending show beside each entry's own facts: the project's names, its accounts' balances, and the
// money waiting to leave each account, whose entries' own facts it reads too. A list reads it once, then each batch's own (#87); the pending list needs no more.
func sharedFactsOf(c changes.Change) (facts, error) {
	f, err := namesOf(c)
	if err != nil {
		return f, err
	}
	waiting, err := c.Q.PendingEntriesOf(c.Ctx, store.PendingEntriesOfParams{ProjectID: c.ProjectID, PendingApproval: ledger.PendingApproval})
	if err != nil {
		return f, err
	}
	if err := f.readEntries(c, waiting); err != nil {
		return f, err
	}
	if f.balances, err = accounts.Balances(c.Ctx, c.Q, c.ProjectID, c.Access.Unseen(c.ProjectID)); err != nil {
		return f, err
	}
	for _, entry := range waiting {
		account, moves := f.accountOf[entry.ID]
		if moved := entry.Kind.Signed(entry.Amount); moves && moved < 0 && f.tableSeen(c.Access, c.ProjectID, entry.ID) {
			f.waitingOut[account] = f.waitingOut[account] - moved
		}
	}
	return f, nil
}

// namesOf reads the names an entry's facts give - the project's items and tables, accounts, payment methods and suppliers,
// and every person's - with no money and no entry's own facts yet: what a history screen reads once, then the entries of each batch (#87).
func namesOf(c changes.Change) (facts, error) {
	q, ctx, projectID := c.Q, c.Ctx, c.ProjectID
	f := linkedFacts()
	f.places, f.files = map[uuid.UUID]store.EntryTable{}, map[uuid.UUID][]store.EntryFilesOfRow{}
	f.tables, f.items = map[uuid.UUID]structure.Table{}, map[uuid.UUID]structure.Item{}
	f.accounts, f.paymentMethods, f.suppliers = map[uuid.UUID]string{}, map[uuid.UUID]string{}, map[uuid.UUID]store.Supplier{}
	f.waitingOut = map[uuid.UUID]fixed.Number{}
	items, err := structure.ItemsOf(ctx, q, projectID, c.Language)
	if err != nil {
		return f, err
	}
	for _, item := range items {
		f.items[item.ID] = item
		for _, table := range item.Tables {
			f.tables[table.ID] = table
		}
	}
	accountRows, err := q.AccountsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range accountRows {
		f.accounts[row.ID] = row.Name
	}
	methods, err := q.PaymentMethodsOf(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range methods {
		f.paymentMethods[row.ID] = row.Name
	}
	suppliers, err := q.ProjectSuppliers(ctx, projectID)
	if err != nil {
		return f, err
	}
	for _, row := range suppliers {
		f.suppliers[row.ID] = row
	}
	f.authors, err = peopleNames(ctx, q)
	return f, err
}

// readEntries adds to f the own facts of entries - their tables, their links and files - named in one JSON list (#87). An entry read again
// is read whole again.
func (f facts) readEntries(c changes.Change, entries []store.Entry) error {
	q, ctx := c.Q, c.Ctx
	named := entriesNamed(entries)
	for _, entry := range entries {
		delete(f.files, entry.ID)
	}
	tables, err := q.EntryTablesOf(ctx, named)
	if err != nil {
		return err
	}
	for _, row := range tables {
		f.places[row.EntryID] = row
	}
	if err := f.readLinks(c, named); err != nil {
		return err
	}
	files, err := q.EntryFilesOf(ctx, named)
	if err != nil {
		return err
	}
	for _, row := range files {
		f.files[row.EntryID] = append(f.files[row.EntryID], row)
	}
	return nil
}

// linkedFacts is facts holding no account, method or supplier yet.
func linkedFacts() facts {
	return facts{accountOf: map[uuid.UUID]uuid.UUID{}, methodOf: map[uuid.UUID]uuid.UUID{}, supplierIDs: map[uuid.UUID]uuid.UUID{}}
}

// readLinks adds to f the account, payment method and supplier of the entries named, one JSON list of ids.
func (f facts) readLinks(c changes.Change, named string) error {
	accountLinks, err := c.Q.EntryAccountsOf(c.Ctx, named)
	methodLinks, methodsErr := c.Q.EntryPaymentMethodsOf(c.Ctx, named)
	supplierLinks, suppliersErr := c.Q.EntrySuppliersOf(c.Ctx, named)
	for _, row := range accountLinks {
		f.accountOf[row.EntryID] = row.AccountID
	}
	for _, row := range methodLinks {
		f.methodOf[row.EntryID] = row.PaymentMethodID
	}
	for _, row := range supplierLinks {
		f.supplierIDs[row.EntryID] = row.SupplierID
	}
	return errors.Join(err, methodsErr, suppliersErr)
}

// entriesNamed is the ids of entries as the JSON list the per-entry queries read (#87).
func entriesNamed(entries []store.Entry) string {
	ids := make([]uuid.UUID, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return db.IDList(ids)
}
