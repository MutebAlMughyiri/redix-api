// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// Change changes the entry entryID of c's project to typed as caller, and is the entry as kept (UC-033): changes.NotFound for an entry caller
// does not see; notYourEntry (403) for one they may not handle, who can never read its last change (BR-42); appTooOld (409) for a change that
// carries no last change, sent by an app older than it; a change made before the entry's last change is answered as kept when the entry already
// holds it, sent again after its answer was lost (AC-16.3, findings row 687), and refused otherwise, so it never overwrites a change made since:
// as where the entry stands refuses it, entryApproved (BR-11) or entryWaitingForDecision, and as entryChangedSince (409) when nothing else does
// (the owner, 28 Dec 2026); then where the entry stands, the rest of refusalOfChange, then every check a new entry passes. The one rule both
// doors call, the app's route and the web's Change (redix-api #166, findings row 292).
func Change(c changes.Change, caller access.Caller, entryID uuid.UUID, typed Request) (any, error) {
	existing, err := seenEntry(c, caller, entryID)
	if err != nil {
		return nil, err
	}
	typed.ID = existing.ID
	status, code := refusalOfChange(existing, caller)
	if status == http.StatusForbidden {
		return nil, changes.Refuse(status, code)
	}
	if typed.LastChange == 0 {
		return nil, changes.Refuse(http.StatusConflict, "appTooOld")
	}
	lastChange, err := LastChangeOf(c, existing.ID)
	if err != nil {
		return nil, err
	}
	if typed.LastChange < lastChange {
		refusal := changes.Refuse(http.StatusConflict, "entryChangedSince")
		if code != "" {
			refusal = changes.Refuse(status, code)
		}
		return heldAlready(c, typed, existing, refusal)
	}
	if code != "" {
		return nil, changes.Refuse(status, code)
	}
	return kept(c, typed, existing)
}

// LastChangeOf is the last change of the entry entryID of c's project: the newest History line about it or one of its parts, as history.Owners names
// them, which every entry has from the line that recorded it. A person changing the entry sends it back (Request.LastChange), so Change knows
// whether the entry changed since they read it (the owner, 28 Dec 2026).
func LastChangeOf(c changes.Change, entryID uuid.UUID) (int64, error) {
	pairs := [][2]string{{"Entries", entryID.String()}}
	for table, owners := range history.Owners {
		if slices.Contains(owners, "Entries") {
			pairs = append(pairs, [2]string{table, entryID.String()})
		}
	}
	return c.Q.LastChangeOf(c.Ctx, store.LastChangeOfParams{Records: history.RecordList(pairs), ProjectID: c.ProjectID})
}

// heldAlready is existing as kept when it holds what typed asks of it, its table and rows among them (rowsHeld) and the file typed names
// wherever it is among its files (fileOf), and refused otherwise.
func heldAlready(c changes.Change, typed Request, existing store.Entry, refused error) (any, error) {
	t, err := tableOf(c, typed)
	if err != nil {
		return nil, refused
	}
	edited, err := entryOf(c, projectFactsOf(c), typed, t, existing.ID)
	if err != nil {
		return nil, refused
	}
	files, err := filesOf(c, existing.ID)
	if err != nil {
		return nil, err
	}
	held, err := rowsHeld(c, typed, existing.ID, t, fileOf(files, typed.AttachmentID))
	if err != nil {
		return nil, err
	}
	if !held || edited.Kind != existing.Kind || edited.EntryDate != existing.EntryDate || edited.Amount != existing.Amount ||
		edited.Movement != existing.Movement || edited.Description != existing.Description || edited.ColumnValues != existing.ColumnValues {
		return nil, refused
	}
	return t.answer(c, typed, existing)
}

// fileOf is the file of files that attachmentID names, as rowsHeld compares an entry's file, the oldest when it names none of them: a file sent
// back is kept where it is among the entry's files (replace, findings row 345), and one that replaced the entry's file follows any file added
// before it, so a change sent again finds its file wherever it lies.
func fileOf(files []store.EntryFilesOfRow, attachmentID uuid.UUID) []store.EntryFilesOfRow {
	if at := slices.IndexFunc(files, func(file store.EntryFilesOfRow) bool { return file.AttachmentID == attachmentID }); at >= 0 {
		return files[at : at+1]
	}
	return files[:min(1, len(files))]
}

// refusalOfChange is why caller cannot change entry: entryApproved (409), since what is approved never changes (BR-11);
// notYourEntry (403) for one they may not handle; entryWaitingForDecision (409) for one waiting, unless they manage any entry.
func refusalOfChange(entry store.Entry, caller access.Caller) (int, string) {
	switch {
	case entry.Status == ledger.Approved:
		return http.StatusConflict, "entryApproved"
	case !mayHandle(entry, caller):
		return http.StatusForbidden, "notYourEntry"
	case entry.Status == ledger.PendingApproval && !caller.Access.Holds(entry.ProjectID, access.ManageAnyEntry):
		return http.StatusConflict, "entryWaitingForDecision"
	}
	return 0, ""
}

// changeRefusal is the code a change of entry by caller would be refused with now, empty while they may change it: projectFinished in a
// finished project (AC-04.1), the refusals of refusalOfChange, then unknownTable while they may not record its kind, whose tables are not
// offered to them (offered). The reason the app and the web show under a gray Edit (the owner, 24 Nov 2026, findings row 398).
func changeRefusal(entry store.Entry, caller access.Caller, finished bool) string {
	if finished {
		return "projectFinished"
	}
	if _, refused := refusalOfChange(entry, caller); refused != "" {
		return refused
	}
	if !caller.Access.Holds(entry.ProjectID, recordedWith(entry.Kind)) {
		return "unknownTable"
	}
	return ""
}

// mayHandle says whether caller may act on entry at all: they entered it, or they manage any entry once it is sent; a draft
// is its author's alone until it is sent (BR-42).
func mayHandle(entry store.Entry, caller access.Caller) bool {
	return entry.CreatedByUserID == caller.UserID || (entry.Status != ledger.Draft && caller.Access.Holds(entry.ProjectID, access.ManageAnyEntry))
}

// Typed is the entry entryID of c's project as caller would type it again: the request that records it as it stands, its amount and its
// movement type as typed, which the web's Change fills Add entry with (redix-api #166, UC-013). changes.NotFound for an
// entry caller does not see; otherwise the error is the database's.
func Typed(c changes.Change, caller access.Caller, entryID uuid.UUID) (Request, error) {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return Request{}, err
	}
	known, err := FactsOf(c, []store.Entry{entry})
	if err != nil {
		return Request{}, err
	}
	columns, err := askedOf(c, entry, known)
	if err != nil {
		return Request{}, err
	}
	typed, err := known.Given(entry)
	if err != nil {
		return Request{}, err
	}
	asked := typed.askedFor(columns)
	asked.LastChange, err = LastChangeOf(c, entry.ID)
	return asked, err
}

// askedOf is the columns an entry of the table entry is in is asked now.
func askedOf(c changes.Change, entry store.Entry, known Facts) ([]structure.Column, error) {
	columns, err := structure.ColumnsOf(c.Ctx, c.Q, entry.ProjectID)
	return askedIn(columns, known.TableOf(entry)), err
}

// askedFor is the entry holding only what columns ask. What a column removed since held stays on the entry kept, not on the one typed again (D2).
func (r Request) askedFor(columns []structure.Column) Request {
	asked := Request{ID: r.ID, ItemID: r.ItemID, TableID: r.TableID, Date: r.Date, Amount: r.Amount, AccountID: r.AccountID}
	for _, column := range columns {
		switch column.Holds {
		case structure.Movement:
			asked.Movement = r.Movement
		case structure.Description:
			asked.Description = r.Description
		case structure.Supplier:
			asked.SupplierID = r.SupplierID
		case structure.PaymentMethod:
			asked.PaymentMethodID = r.PaymentMethodID
		case structure.Agreement:
			asked.IsOutsideContract = r.IsOutsideContract
		case structure.File:
			asked.AttachmentID = r.AttachmentID
		case structure.Number, structure.Money:
			if number, typed := fixed.TypedIn(r.ColumnValues.Values[column.Key]); typed {
				asked.ColumnValues.Set(column.Key, number.TwoDecimals())
			}
		default:
			if value, has := r.ColumnValues.Values[column.Key]; has {
				asked.ColumnValues.Set(column.Key, value)
			}
		}
	}
	return asked
}
