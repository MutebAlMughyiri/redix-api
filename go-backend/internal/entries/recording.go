// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/zones"
	"github.com/google/uuid"
)

// refusedOver is a refusal of a recorded entry, which names the column it was refused over, "" for none (Refusal.Of with columnKey).
func refusedOver(status int, code, column string) error {
	return changes.RefuseOver(status, code, "columnKey", column)
}

// statusView is where an entry stands (EntryStatusView): what answers an upload sent again.
type statusView struct {
	ID              uuid.UUID `json:"id"`
	Number          int64     `json:"number"`
	Status          named     `json:"status"`
	RejectionReason string    `json:"rejectionReason"`
}

// Change changes the entry entryID of c's project to typed as caller, and is the entry as kept (UC-033): changes.NotFound for an entry caller
// does not see, the refusals of refusalOfChange, then every check a new entry passes. The one rule both doors call, the app's route and the
// web's Change (redix-api #166, findings row 292).
func Change(c changes.Change, caller access.Caller, entryID uuid.UUID, typed Request) (any, error) {
	existing, err := seenEntry(c, caller, entryID)
	if err != nil {
		return nil, err
	}
	if status, code := refusalOfChange(existing, caller); code != "" {
		return nil, changes.Refuse(status, code)
	}
	typed.ID = existing.ID
	return kept(c, typed, existing)
}

// refusalOfChange is why caller cannot change entry (EntryChanges.RefusalOf): entryApproved (409), since what is approved never changes (BR-11);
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

// recordedWith is the permission an entry of kind is recorded with, which offers its tables (offered): RecordEntries for a purchase or a
// contractor payment, MoveMoney for revenue and a partner's capital.
func recordedWith(kind int64) access.Permission {
	if kind == ledger.Purchase || kind == ledger.ContractorPayment {
		return access.RecordEntries
	}
	return access.MoveMoney
}

// mayHandle says whether caller may act on entry at all (EntryChanges.MayHandle): they entered it, or they manage any entry once it is sent; a draft
// is its author's alone until it is sent (BR-42).
func mayHandle(entry store.Entry, caller access.Caller) bool {
	return entry.CreatedByUserID == caller.UserID || (entry.Status != ledger.Draft && caller.Access.Holds(entry.ProjectID, access.ManageAnyEntry))
}

// kept keeps typed as a new entry, or in place of existing, and is what its table answers for it (EntryRecording.SaveAsync): unknownTable (400)
// for a table the caller is not offered, then the refusals of refusal, naming the column.
func kept(c changes.Change, typed Request, existing store.Entry) (any, error) {
	t, err := tableOf(c, typed)
	if err != nil {
		return nil, err
	}
	entry, amount, err := entryOf(c, typed, t, existing.ID)
	if err != nil {
		return nil, err
	}
	if existing.ID == uuid.Nil {
		err = add(c, entry, typed, t, true)
	} else {
		entry, err = replace(c, existing, entry, typed, t)
	}
	if err != nil {
		return nil, err
	}
	return t.form.answer(c, typed, entry, amount)
}

// Typed is the entry entryID of c's project as caller would type it again: the request that records it as it stands, its amount as typed - a
// credit note's without the minus, as Add entry shows it - which the web's Change fills Add entry with (redix-api #166). changes.NotFound for an
// entry caller does not see; otherwise the error is the database's.
func Typed(c changes.Change, caller access.Caller, entryID uuid.UUID) (Request, error) {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return Request{}, err
	}
	known, err := factsOf(c, []store.Entry{entry})
	if err != nil {
		return Request{}, err
	}
	item, columns, err := askedOf(c, entry, known)
	if err != nil {
		return Request{}, err
	}
	typed, err := known.given(entry)
	if err != nil {
		return Request{}, err
	}
	typed.ItemID = item.ID
	return typed.askedFor(columns), nil
}

// askedOf is the item entry went into and the columns an entry of its kind is asked there now: an expense's or a revenue's item, or the project's
// capital item for a partner's money.
func askedOf(c changes.Change, entry store.Entry, known facts) (structure.Item, []structure.Column, error) {
	items, err := structure.ItemsOf(c.Ctx, c.Q, entry.ProjectID)
	columns, columnsErr := structure.ColumnsOf(c.Ctx, c.Q, entry.ProjectID)
	if err := errors.Join(err, columnsErr); err != nil {
		return structure.Item{}, nil, err
	}
	at := slices.IndexFunc(items, func(item structure.Item) bool { return known.isIn(entry, item) })
	if at < 0 {
		return structure.Item{}, nil, nil
	}
	return items[at], askedIn(columns, items[at], entry.Kind), nil
}

// askedFor is the entry holding only what columns ask, its amount as typed: a credit note's without the minus, as Add entry shows it. What a column
// removed since held stays on the entry kept, not on the one typed again (D2).
func (r Request) askedFor(columns []structure.Column) Request {
	asked := Request{ID: r.ID, ItemID: r.ItemID, TableID: r.TableID, Date: r.Date, Amount: r.Amount}
	for _, column := range columns {
		switch column.Holds {
		case structure.Description:
			asked.Description = r.Description
		case structure.Supplier:
			asked.SupplierID = r.SupplierID
		case structure.Account:
			asked.AccountID = r.AccountID
		case structure.PaymentMethod:
			asked.PaymentMethodID = r.PaymentMethodID
		case structure.Agreement:
			asked.IsOutsideContract = r.IsOutsideContract
		case structure.File:
			asked.AttachmentID = r.AttachmentID
		default:
			if value, has := r.ColumnValues.Values[column.Key]; has {
				asked.ColumnValues.Set(column.Key, value)
			}
		}
	}
	if structure.ChosenIn(columns, r.ColumnValues.Values).Sign == structure.Minus && r.Amount.Number < 0 {
		asked.Amount, _ = fixed.TypedIn((-r.Amount.Number).String())
	}
	return asked
}

// Record records typed as a new entry of the change's project through every check Add entry passes, sent for approval when typed.Submit
// (EntryRecording.RecordAsync): whoever decides entries is told unless tellDeciders is false, as a project file's load records them (redix-api
// #132 D7). Each refusal names its column under columnKey. The one way an entry is recorded, by hand or by a project file's load.
func Record(c changes.Change, typed Request, tellDeciders bool) (store.Entry, error) {
	recorder, err := RecorderOf(c)
	if err != nil {
		return store.Entry{}, err
	}
	return recorder.Record(typed, tellDeciders)
}

// Recorder records entries in c's project into the tables offered when it was made, read once for every entry it records - a project file's
// rows - rather than once each (findings row 348). The tables do not change while it records: a contract's money is read when an entry asks it.
type Recorder struct {
	c      changes.Change
	tables []table
}

// RecorderOf is a Recorder of c's change, the tables its actor is offered read now. The error is the database's.
func RecorderOf(c changes.Change) (Recorder, error) {
	tables, err := offered(c, c.Access)
	return Recorder{c: c, tables: tables}, err
}

// Record records typed as Record does, among the tables r read.
func (r Recorder) Record(typed Request, tellDeciders bool) (store.Entry, error) {
	t, err := tableAmong(r.tables, typed)
	if err != nil {
		return store.Entry{}, err
	}
	entry, _, err := entryOf(r.c, typed, t, uuid.Nil)
	if err != nil {
		return store.Entry{}, err
	}
	return entry, add(r.c, entry, typed, t, tellDeciders)
}

// AskedColumns is the columns the table tableID of the item asks an entry, when the actor is offered it (EntryTable.OfferedAsync): unknownTable
// (400) for a table they are not offered.
func AskedColumns(c changes.Change, itemID, tableID uuid.UUID) ([]structure.Column, error) {
	t, err := tableOf(c, Request{ItemID: itemID, TableID: tableID})
	if err != nil {
		return nil, err
	}
	return t.columns, nil
}

// tableOf is the table typed goes into, among those the actor is offered: unknownTable (400) for any other.
func tableOf(c changes.Change, typed Request) (table, error) {
	tables, err := offered(c, c.Access)
	if err != nil {
		return table{}, err
	}
	return tableAmong(tables, typed)
}

// tableAmong is the table of tables typed goes into: unknownTable (400) for one tables do not hold.
func tableAmong(tables []table, typed Request) (table, error) {
	at := slices.IndexFunc(tables, func(t table) bool { return t.item.ID == typed.ItemID && t.id == typed.TableID })
	if at < 0 {
		return table{}, changes.Refuse(http.StatusBadRequest, "unknownTable")
	}
	return tables[at], nil
}

// entryOf is typed as an entry of t, refused as refusal says, with the amount it comes to; editing is the entry it replaces, uuid.Nil for none.
func entryOf(c changes.Change, typed Request, t table, editing uuid.UUID) (store.Entry, fixed.Total, error) {
	if err := refusal(c, typed, t, c.Access, editing); err != nil {
		return store.Entry{}, fixed.Total{}, err
	}
	sign := t.sign(typed)
	amount := t.form.amount(typed, sign)
	entry := store.Entry{ID: typed.ID, ProjectID: c.ProjectID, Kind: t.form.entryKind(sign), Status: ledger.Draft, EntryDate: typed.Date, Amount: amount.Number(),
		Description: typed.description(), ColumnValues: typed.kept().KeptText(), CreatedByUserID: c.Actor, CreatedAt: typed.enteredAt(c.Now),
		ApprovedAt: notApproved}
	if typed.Submit {
		entry.Status = ledger.PendingApproval
	}
	return entry, amount, nil
}

// refusal is why typed cannot go into t (EntryRecording.RefusalOfAsync): the facts - unknownColumn for one its columns do not ask (R8, G10),
// unknownPaymentMethod, accountNotOffered, accountNotForMethod, unknownAttachment; what was typed - invalidDescription, deductionNeedsDescription,
// invalidAmount; the date, invalidDate (BR-12); unknownSupplier; the columns - unknownColumn, invalidColumnValue, requiredColumnMissing on sending
// (FR-41); and invoiceAlreadyAttached (409) for a file on another entry (BR-22). Each names its column, "" for none.
func refusal(c changes.Change, typed Request, t table, held access.Access, editing uuid.UUID) error {
	code, err := refusalOfPayment(c, typed, t, held)
	if err != nil {
		return err
	}
	if code == "" {
		code = refusalOfTyped(typed, t)
	}
	if code == "" {
		dated, err := zones.MayDate(c.Ctx, c.Q, c.ProjectID, typed.Date.Time, c.Now.Time)
		if err != nil {
			return err
		}
		if !dated {
			code = "invalidDate"
		}
	}
	if code == "" {
		if code, err = refusalOfSupplier(c, typed, held); err != nil {
			return err
		}
	}
	if code != "" {
		return refusedOver(http.StatusBadRequest, code, "")
	}
	if reason, column := refusalOfColumns(typed, t.columns); reason != "" {
		return refusedOver(http.StatusBadRequest, reason, column)
	}
	if typed.AttachmentID == uuid.Nil {
		return nil
	}
	onAnother, err := fileOnAnotherEntry(c, typed.AttachmentID, editing)
	if err != nil || !onAnother {
		return err
	}
	return refusedOver(http.StatusConflict, "invoiceAlreadyAttached", "")
}

func refusalOfPayment(c changes.Change, typed Request, t table, held access.Access) (string, error) {
	if typed.givesMoreThan(t.columns) {
		return "unknownColumn", nil
	}
	if code, err := refusalOfMethod(c, typed); code != "" || err != nil {
		return code, err
	}
	if code, err := refusalOfAccount(c, typed, t, held); code != "" || err != nil {
		return code, err
	}
	if typed.AttachmentID == uuid.Nil {
		return "", nil
	}
	if _, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: typed.AttachmentID, ProjectID: c.ProjectID}); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "unknownAttachment", nil
		}
		return "", err
	}
	return "", nil
}

// refusalOfMethod is unknownPaymentMethod for a method named that is not one the project offers; naming none is no refusal (R8).
func refusalOfMethod(c changes.Change, typed Request) (string, error) {
	if typed.PaymentMethodID == uuid.Nil {
		return "", nil
	}
	methods, err := c.Q.PaymentMethodsOf(c.Ctx, c.ProjectID)
	if err != nil || slices.ContainsFunc(methods, func(method store.PaymentMethod) bool { return method.ID == typed.PaymentMethodID && method.IsActive }) {
		return "", err
	}
	return "unknownPaymentMethod", nil
}

// refusalOfAccount is accountNotOffered for an account named that the actor may not move money in, and accountNotForMethod for one the method named
// does not pay from; naming none is no refusal (R8).
func refusalOfAccount(c changes.Change, typed Request, t table, held access.Access) (string, error) {
	if typed.AccountID == uuid.Nil {
		return "", nil
	}
	listed, err := c.Q.AccountsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return "", err
	}
	chargesAny, offering := held.Holds(c.ProjectID, access.ChargeAnyAccount), accounts.ForExpense
	if t.isRevenue() {
		offering = accounts.ForRevenue
	}
	if !slices.ContainsFunc(listed, func(account store.AccountsOfRow) bool {
		return account.ID == typed.AccountID && accounts.Offered(account.IsActive, account.CustodianID, c.Actor, chargesAny, offering)
	}) {
		return "accountNotOffered", nil
	}
	if typed.PaymentMethodID == uuid.Nil {
		return "", nil
	}
	paysFrom, err := c.Q.MethodPaysFrom(c.Ctx, store.MethodPaysFromParams{PaymentMethodID: typed.PaymentMethodID, AccountID: typed.AccountID})
	if err != nil || paysFrom {
		return "", err
	}
	return "accountNotForMethod", nil
}

// refusalOfSupplier is unknownSupplier for a supplier named that the caller may not use, as the suppliers' own rule says (suppliers.MayName, BR-19,
// findings row 356); naming none is no refusal (redix-api #129).
func refusalOfSupplier(c changes.Change, typed Request, held access.Access) (string, error) {
	if typed.SupplierID == uuid.Nil {
		return "", nil
	}
	mayName, err := suppliers.MayName(c.Ctx, c.Q, c.ProjectID, typed.SupplierID, c.Actor, held)
	if err != nil || mayName {
		return "", err
	}
	return "unknownSupplier", nil
}

func refusalOfTyped(typed Request, t table) string {
	description, total := typed.description(), typed.Amount.Total()
	if tooLong(description, DescriptionMaxLength) {
		return "invalidDescription"
	}
	if _, asksReason := structure.Held(t.columns, structure.Description); asksReason && !t.isRevenue() && total.Number() < 0 && description == "" {
		return "deductionNeedsDescription"
	}
	if t.sign(typed) == structure.Minus && total.Number() < 0 {
		return "invalidAmount"
	}
	if !typed.Amount.IsAcceptableMoney() || total.Number() == 0 || (t.isRevenue() && total.Number() < 0) {
		return "invalidAmount"
	}
	return ""
}

// refusalOfColumns is why typed's column values do not fit columns, the ones its table asks, or, when sending, a required one is empty (FR-41), and
// the column's key; "" when they fit. Every column whose value the entry keeps is checked the same way, whatever it is (redix-api #129, R5).
func refusalOfColumns(typed Request, columns []structure.Column) (string, string) {
	values := typed.kept()
	for _, key := range values.Keys {
		column, asked := structure.Keyed(columns, key)
		if !asked {
			return "unknownColumn", key
		}
		if !column.Accepts(values.Values[key]) {
			return "invalidColumnValue", key
		}
	}
	if !typed.Submit {
		return "", ""
	}
	if missing := missingOf(typed, columns); len(missing) > 0 {
		return "requiredColumnMissing", missing[0]
	}
	return "", ""
}

// missingOf is the keys of the required columns typed gives nothing, in their order (EntryAnswers.MissingOf).
func missingOf(typed Request, columns []structure.Column) []string {
	var missing []string
	for _, column := range columns {
		if column.IsRequired && !typed.gives(column) {
			missing = append(missing, column.Key)
		}
	}
	return missing
}

// fileOnAnotherEntry says whether the file, or the same bytes, is on an entry of the project other than editing already (BR-22).
func fileOnAnotherEntry(c changes.Change, attachmentID, editing uuid.UUID) (bool, error) {
	attachment, err := c.Q.AttachmentOf(c.Ctx, store.AttachmentOfParams{ID: attachmentID, ProjectID: c.ProjectID})
	if err != nil {
		return false, err
	}
	return c.Q.FileOnAnotherEntry(c.Ctx, store.FileOnAnotherEntryParams{ProjectID: c.ProjectID, Sha256: attachment.Sha256, Editing: editing})
}

// add keeps a new entry under its project's next number (FR-54), with its line - sent, or created - and each of its rows with its line. When it is sent,
// its decision is kept, and the deciders are told once its rows say its table (EntryRecording.AddAsync, #106 R11).
func add(c changes.Change, entry store.Entry, typed Request, t table, tellDeciders bool) error {
	number, err := c.Q.NextEntryNumber(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	entry.Number = number
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(entry)); err != nil {
		return err
	}
	sent := entry.Status == ledger.PendingApproval
	action := history.Create
	if sent {
		action = history.Submit
	}
	if err := c.Record(action, "Entries", entry.ID, nil, fields(entry)); err != nil {
		return err
	}
	if err := keepRows(c, typed, entry, t); err != nil || !sent {
		return err
	}
	return sendOff(c, entry, tellDeciders)
}

// keepRows writes what the entry's table adds to it, the account, payment method and supplier it names, each a row of its own (R8), and its file.
func keepRows(c changes.Change, typed Request, entry store.Entry, t table) error {
	if err := t.form.keep(c, typed, entry, t); err != nil {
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
	role := fileRole(entry.Kind)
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

// sendOff records that entry was sent for approval and, when tellDeciders, tells whoever decides entries in its project, but the sender
// (TellDecidersAsync).
func sendOff(c changes.Change, entry store.Entry, tellDeciders bool) error {
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: submitted, UserID: c.Actor, At: c.Now}); err != nil || !tellDeciders {
		return err
	}
	deciders, err := c.Q.HoldersOf(c.Ctx, store.HoldersOfParams{ProjectID: c.ProjectID, Permission: string(access.ApproveEntries)})
	if err != nil {
		return err
	}
	for _, userID := range deciders {
		if userID != c.Actor {
			if err := tell(c, entry, userID, notifications.EntrySubmitted); err != nil {
				return err
			}
		}
	}
	return nil
}

// tell tells userID kind about entry, which tapping it opens (NotificationsEndpoints.About); nobody is told of an entry whose table they do not see
// (#106 R11).
func tell(c changes.Change, entry store.Entry, userID uuid.UUID, kind notifications.Kind) error {
	hidden, err := c.Q.EntryHiddenFrom(c.Ctx, store.EntryHiddenFromParams{EntryID: entry.ID, UserID: userID, ProjectID: entry.ProjectID})
	if err != nil || hidden {
		return err
	}
	return notifications.TellOfEntry(c.Ctx, c.Q, userID, entry.ProjectID, entry.ID, kind, c.Now)
}

// replace puts edited in place of existing, keeping who entered it and when, and its status unless it is sent now (EntryChanges.ReplaceAsync);
// of its files only the oldest is replaced, the one the edit form shows and sends back, a file shared onto it later staying (redix-app #115, R5),
// and one sent back that it already holds is not added twice (findings row 345).
func replace(c changes.Change, existing, edited store.Entry, typed Request, t table) (store.Entry, error) {
	files, err := filesOf(c, existing.ID)
	if err != nil {
		return existing, err
	}
	if err := removeRows(c, existing.ID, files[:min(1, len(files))]); err != nil {
		return existing, err
	}
	if slices.ContainsFunc(files[min(1, len(files)):], func(file store.EntryFilesOfRow) bool { return file.AttachmentID == typed.AttachmentID }) {
		typed.AttachmentID = uuid.Nil
	}
	sending := edited.Status == ledger.PendingApproval && existing.Status != ledger.PendingApproval
	after := existing
	after.Kind, after.EntryDate, after.Amount, after.Description, after.ColumnValues = edited.Kind, edited.EntryDate, edited.Amount, edited.Description,
		edited.ColumnValues
	if edited.Status == ledger.PendingApproval {
		after.Status = ledger.PendingApproval
	}
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return after, err
	}
	action := history.Update
	if sending {
		action = history.Submit
	}
	was, is := history.Changed(fields(existing), fields(after))
	if err := c.Record(action, "Entries", after.ID, was, is); err != nil {
		return after, err
	}
	if err := keepRows(c, typed, after, t); err != nil || !sending {
		return after, err
	}
	return after, sendOff(c, after, true)
}

// filesOf is the entry's files, the oldest first.
func filesOf(c changes.Change, entryID uuid.UUID) ([]store.EntryFilesOfRow, error) {
	return c.Q.EntryFilesOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
}

// removeRows removes what the entry holds - of its files only files - each with its Delete line (EntryChanges.RemoveDetailsAsync).
func removeRows(c changes.Change, entryID uuid.UUID, files []store.EntryFilesOfRow) error {
	expenses, err := c.Q.ExpenseDetailsOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
	if err != nil {
		return err
	}
	for _, row := range expenses {
		if err := c.Remove("ExpenseDetails", entryID, map[string]any{"ItemId": row.ItemID, "SubgroupId": row.SubgroupID},
			func() error { return c.Q.RemoveExpenseDetails(c.Ctx, entryID) }); err != nil {
			return err
		}
	}
	known := linkedFacts()
	if err := known.readLinks(c, db.IDList([]uuid.UUID{entryID})); err != nil {
		return err
	}
	for _, link := range linksOf(c, entryID, known.accountOf[entryID], known.methodOf[entryID], known.supplierIDs[entryID]) {
		if link.id == uuid.Nil {
			continue
		}
		if err := c.Remove(link.table, entryID, map[string]any{link.field: link.id}, link.remove); err != nil {
			return err
		}
	}
	payments, err := c.Q.PaymentDetailsOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
	if err != nil {
		return err
	}
	for _, row := range payments {
		if err := c.Remove("ContractorPaymentDetails", entryID, map[string]any{"ContractId": row.ContractID, "IsOutsideContract": row.IsOutsideContract},
			func() error { return c.Q.RemovePaymentDetails(c.Ctx, entryID) }); err != nil {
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
	revenues, err := c.Q.RevenueDetailsOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
	if err != nil {
		return err
	}
	for _, row := range revenues {
		if err := c.Remove("RevenueDetails", entryID, map[string]any{"ItemId": row.ItemID, "SubgroupId": row.SubgroupID},
			func() error { return c.Q.RemoveRevenueDetails(c.Ctx, entryID) }); err != nil {
			return err
		}
	}
	capital, err := c.Q.CapitalDetailsOf(c.Ctx, db.IDList([]uuid.UUID{entryID}))
	if err != nil {
		return err
	}
	for _, row := range capital {
		if err := c.Remove("CapitalMovementDetails", entryID, map[string]any{"PartnerId": row.PartnerID}, func() error { return c.Q.RemoveCapitalDetails(c.Ctx, entryID) }); err != nil {
			return err
		}
	}
	return nil
}
