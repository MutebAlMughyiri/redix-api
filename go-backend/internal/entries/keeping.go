// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
)

// add keeps a new entry under its project's next number (FR-54), with its line - sent, or created - and each of its rows with its line, and is the
// entry as kept. When it is sent, its decision is kept, and the deciders are told once its rows say its table (#106 R11).
func add(c changes.Change, entry store.Entry, typed Request, t table, tellDeciders bool) (store.Entry, error) {
	number, err := c.Q.NextEntryNumber(c.Ctx, c.ProjectID)
	if err != nil {
		return entry, err
	}
	entry.Number = number
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(entry)); err != nil {
		return entry, err
	}
	sent := entry.Status == ledger.PendingApproval
	action := historyaction.Create
	if sent {
		action = historyaction.Submit
	}
	if err := c.Record(action, "Entries", entry.ID, nil, fields(entry)); err != nil {
		return entry, err
	}
	if err := keepRows(c, typed, entry, t); err != nil || !sent {
		return entry, err
	}
	return entry, sendOff(c, entry, tellDeciders)
}

// keepRows writes the table the entry is in, the account, payment method and supplier it names, each a row of its own (R8), and its file.
func keepRows(c changes.Change, typed Request, entry store.Entry, t table) error {
	if err := t.keep(c, typed, entry); err != nil {
		return err
	}
	for _, link := range linksOf(c, entry.ID, typed.AccountID, typed.PaymentMethodID, typed.SupplierID) {
		if link.id == uuid.Nil {
			continue
		}
		if err := addDetail(c, link.table, entry.ID, map[string]any{link.field: link.id}, link.add); err != nil {
			return err
		}
	}
	if typed.AttachmentID == uuid.Nil {
		return nil
	}
	role := entry.Kind.FileRole()
	return addDetail(c, "EntryAttachments", entry.ID, map[string]any{"AttachmentId": typed.AttachmentID, "Role": role},
		func() error {
			return c.Q.AddEntryFile(c.Ctx, store.AddEntryFileParams{EntryID: entry.ID, AttachmentID: typed.AttachmentID, Role: role})
		})
}

// link is a row naming something of the project an entry's column holds: the History table it is in, the field and id it names, and its writes.
type link struct {
	table, field string
	id           uuid.UUID
	add, remove  func() error
}

// linksOf is the links of the entry entryID to the account, the payment method and the supplier named, uuid.Nil for none.
func linksOf(c changes.Change, entryID, accountID, methodID, supplierID uuid.UUID) []link {
	return []link{
		{"EntryAccounts", "AccountId", accountID, func() error {
			return c.Q.AddEntryAccount(c.Ctx, store.AddEntryAccountParams{EntryID: entryID, AccountID: accountID})
		}, func() error { return c.Q.RemoveEntryAccount(c.Ctx, entryID) }},
		{"EntryPaymentMethods", "PaymentMethodId", methodID, func() error {
			return c.Q.AddEntryPaymentMethod(c.Ctx, store.AddEntryPaymentMethodParams{EntryID: entryID, PaymentMethodID: methodID})
		}, func() error { return c.Q.RemoveEntryPaymentMethod(c.Ctx, entryID) }},
		{"EntrySuppliers", "SupplierId", supplierID, func() error {
			return c.Q.AddEntrySupplier(c.Ctx, store.AddEntrySupplierParams{EntryID: entryID, SupplierID: supplierID})
		}, func() error { return c.Q.RemoveEntrySupplier(c.Ctx, entryID) }},
	}
}

// sendOff records that entry was sent for approval and, when tellDeciders, tells whoever decides entries in its project, the sender told
// nothing of their own act (notifications.Tell).
func sendOff(c changes.Change, entry store.Entry, tellDeciders bool) error {
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: ledger.SubmittedBy, UserID: c.Actor, At: c.Now}); err != nil || !tellDeciders {
		return err
	}
	deciders, err := c.Q.HoldersOf(c.Ctx, store.HoldersOfParams{ProjectID: c.ProjectID, Permission: string(access.ApproveEntries)})
	if err != nil {
		return err
	}
	for _, userID := range deciders {
		if err := tell(c, entry, userID, notifications.EntrySubmitted); err != nil {
			return err
		}
	}
	return nil
}

// tell tells userID kind about entry, which tapping it opens; nobody is told of their own act (notifications.MayTell), nor of an entry whose table
// they do not see (#106 R11). The first is asked first, as it reads nothing: an import approves each of its entries in their author's name
// (redix-api #240).
func tell(c changes.Change, entry store.Entry, userID uuid.UUID, kind notifications.Kind) error {
	if !notifications.MayTell(c, userID) {
		return nil
	}
	hidden, err := c.Q.EntryHiddenFrom(c.Ctx, store.EntryHiddenFromParams{EntryID: entry.ID, UserID: userID, ProjectID: entry.ProjectID})
	if err != nil || hidden {
		return err
	}
	return notifications.TellOfEntry(c, userID, entry.ID, kind)
}

// replace puts edited in place of existing, keeping who entered it and when, and its status unless it is sent now;
// of its files only the oldest is replaced, the one the edit form shows and sends back, a file shared onto it later staying (redix-app #115, R5),
// and one sent back that it already holds is not added twice (findings row 345).
func replace(c changes.Change, existing, edited store.Entry, typed Request, t table) (store.Entry, error) {
	files, err := filesOf(c, existing.ID)
	if err != nil {
		return existing, err
	}
	if slices.ContainsFunc(files[min(1, len(files)):], func(file store.EntryFilesOfRow) bool { return file.AttachmentID == typed.AttachmentID }) {
		typed.AttachmentID = uuid.Nil
	}
	oldest := files[:min(1, len(files))]
	held, err := rowsHeld(c, typed, existing.ID, t, oldest)
	if err != nil {
		return existing, err
	}
	if !held {
		if err := removeRows(c, existing.ID, oldest); err != nil {
			return existing, err
		}
	}
	sending := edited.Status == ledger.PendingApproval && existing.Status != ledger.PendingApproval
	after := existing
	after.Kind, after.EntryDate, after.Amount, after.Movement, after.Description, after.ColumnValues = edited.Kind, edited.EntryDate, edited.Amount,
		edited.Movement, edited.Description, edited.ColumnValues
	if edited.Status == ledger.PendingApproval {
		after.Status = ledger.PendingApproval
	}
	action := historyaction.Update
	if sending {
		action = historyaction.Submit
	}
	if err := c.SaveAs(action, "Entries", after.ID, fields(existing), fields(after), func() error {
		return c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after))
	}); err != nil {
		return after, err
	}
	if !held {
		if err := keepRows(c, typed, after, t); err != nil {
			return after, err
		}
	}
	if !sending {
		return after, nil
	}
	return after, sendOff(c, after, true)
}

// rowsHeld says whether the entry entryID already holds every row typed names - the table it is in, the account, payment method and supplier, and
// as its oldest file the one the edit form sends back - so a save as it was removes and adds none of them, writing no History line (UC-069 R8,
// findings row 528).
func rowsHeld(c changes.Change, typed Request, entryID uuid.UUID, t table, oldest []store.EntryFilesOfRow) (bool, error) {
	named := db.IDList([]uuid.UUID{entryID})
	places, err := c.Q.EntryTablesOf(c.Ctx, named)
	if err != nil {
		return false, err
	}
	held := linkedFacts()
	if err := held.readLinks(c, named); err != nil {
		return false, err
	}
	file := uuid.Nil
	for _, kept := range oldest {
		file = kept.AttachmentID
	}
	return slices.Equal(places, []store.EntryTable{t.placeOf(typed, entryID)}) && held.AccountOf[entryID] == typed.AccountID &&
		held.methodOf[entryID] == typed.PaymentMethodID && held.supplierIDs[entryID] == typed.SupplierID && file == typed.AttachmentID, nil
}

// filesOf is the entry's files, the oldest first.
func filesOf(c changes.Change, entryID uuid.UUID) ([]store.EntryFilesOfRow, error) {
	return c.Q.EntryFilesOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
}

// removeRows removes what the entry holds - of its files only files - each with its Delete line.
func removeRows(c changes.Change, entryID uuid.UUID, files []store.EntryFilesOfRow) error {
	places, err := c.Q.EntryTablesOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
	if err != nil {
		return err
	}
	for _, row := range places {
		if err := c.Remove("EntryTables", entryID, placeFields(row), func() error { return c.Q.RemoveEntryTable(c.Ctx, entryID) }); err != nil {
			return err
		}
	}
	known := linkedFacts()
	if err := known.readLinks(c, db.IDList([]uuid.UUID{entryID})); err != nil {
		return err
	}
	for _, link := range linksOf(c, entryID, known.AccountOf[entryID], known.methodOf[entryID], known.supplierIDs[entryID]) {
		if link.id == uuid.Nil {
			continue
		}
		if err := c.Remove(link.table, entryID, map[string]any{link.field: link.id}, link.remove); err != nil {
			return err
		}
	}
	for _, file := range files {
		if err := c.Remove("EntryAttachments", entryID, map[string]any{"AttachmentId": file.AttachmentID, "Role": file.Role},
			func() error {
				return c.Q.RemoveEntryFile(c.Ctx, store.RemoveEntryFileParams{EntryID: entryID, AttachmentID: file.AttachmentID})
			}); err != nil {
			return err
		}
	}
	return nil
}
