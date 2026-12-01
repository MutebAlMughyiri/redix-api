// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/google/uuid"
)

// ApprovalReasonMaxLength is the longest reason for a rejection (ApprovalsEndpoints.ReasonMaxLength): the API's check, and the number the web's
// field holds the browser to and the app reads (redix-api #107 R8).
const ApprovalReasonMaxLength = 500

// Routes keeps the ledger.
type Routes struct {
	database db.DB
	clock    clock.Clock
	writer   changes.Writer
}

// Map routes the ledger. Recording and changing an entry ask only that the caller reads the project, since which table they may enter is the
// table's to say; sending and describing need RecordEntries; deciding needs ApproveEntries; deleting follows the entry, DeleteEntries before
// approval and RemoveApprovedEntries after it (redix-api #119).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, clock: clock, writer: changes.Writer{Database: database, Clock: clock}}
	const project = "/projects/{projectId:guid}"
	reads := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ReadProject, handler) }
	router.Handle("GET", project+"/entry-tables", reads(s.entryTables))
	router.Handle("GET", project+"/items/{itemId:guid}/tables", reads(s.itemTables))
	router.Handle("GET", project+"/tables", reads(s.sightTables))
	router.Handle("POST", project+"/entries/{entryId:guid}/invoice", gate.Changes(access.RecordEntries, s.attach))
	router.Handle("GET", project+"/reports/items/{itemId:guid}", gate.Needs(access.SeeReports, s.itemReportRoute))
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}", gate.Needs(access.SeeReports, s.contractReportRoute))
	router.Handle("GET", project+"/accounts/history", reads(s.accountHistory))
	router.Handle("GET", project+"/partners/history", reads(s.partnerHistory))
	router.Handle("GET", project+"/approvals/history", gate.Needs(access.ApproveEntries, s.approvalHistory))
	router.Handle("GET", project+"/history", gate.Needs(access.SeeProjectHistory, s.projectHistory))
	router.Handle("GET", "/me/history", gate.Working(s.myHistory))
	router.Handle("POST", project+"/entries", gate.Changes(access.ReadProject, s.record))
	router.Handle("PUT", project+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.change))
	router.Handle("GET", project+"/entries/{entryId:guid}", reads(s.read))
	router.Handle("GET", project+"/entries/{entryId:guid}/row", reads(s.row))
	router.Handle("GET", project+"/entries/mine", reads(s.mine))
	router.Handle("GET", project+"/entries/count", reads(s.count))
	router.Handle("GET", project+"/entries", reads(s.list))
	router.Handle("POST", project+"/entries/{entryId:guid}/submit", gate.Changes(access.RecordEntries, s.submit))
	router.Handle("PUT", project+"/entries/{entryId:guid}/description", gate.Changes(access.RecordEntries, s.describe))
	router.Handle("DELETE", project+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.delete))
	router.Handle("POST", project+"/entries/{entryId:guid}/restore", gate.Changes(access.RemoveApprovedEntries, s.restore))
	router.Handle("GET", project+"/entries/pending", gate.Needs(access.ApproveEntries, s.pending))
	router.Handle("POST", project+"/entries/approve", gate.Changes(access.ApproveEntries, s.approve))
	router.Handle("POST", project+"/entries/{entryId:guid}/reject", gate.Changes(access.ApproveEntries, s.reject))
}

// entry is the route's entry when it is the project's, not removed and of a table caller sees (Entry.OfProjectAsync, BR-33, redix-api #119,
// #106 R9): 404 otherwise.
func (s Routes) entry(w http.ResponseWriter, r *http.Request, caller access.Caller) (store.Entry, bool) {
	entry, err := seenEntry(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, caller, web.ID(r, "entryId"))
	return entry, !changes.Answered(w, r, err)
}

// seenEntry is the entry entryID of c's project when caller sees it: changes.NotFound for one removed, one of a table they do not see (#106 R9),
// or none.
func seenEntry(c changes.Change, caller access.Caller, entryID uuid.UUID) (store.Entry, error) {
	entry, err := changes.Found(c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: entryID, ProjectID: c.ProjectID}))
	if err == nil && entry.Status == ledger.Removed {
		err = changes.NotFound
	}
	if err == nil {
		err = seen(c.Ctx, c.Q, caller.Access, entry)
	}
	return entry, err
}

// seen is NotFound for an entry of a table held does not see (#106 R9); an entry with no table, a capital movement, is the capital ticks'.
func seen(ctx context.Context, q *store.Queries, held access.Access, entry store.Entry) error {
	tables, err := q.TableOfEntry(ctx, entry.ID)
	if err == nil && slices.ContainsFunc(tables, func(table uuid.UUID) bool { return !held.Sees(entry.ProjectID, table) }) {
		return changes.NotFound
	}
	return err
}

// submit sends a draft or a rejected entry for approval and answers it (UC-028): notYourEntry (403) for one the caller may not handle (BR-42);
// entryNotSubmittable (409) for one already sent; entryIncomplete (400) with every required column left empty under missing (FR-41).
func (s Routes) submit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entryID := web.ID(r, "entryId")
	if s.writer.Write(w, r, caller, func(c changes.Change) error { return Submit(c, caller, entryID) }) {
		s.answerView(w, r, entryID)
	}
}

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

// describeEntryRequest is the body PUT /projects/{projectId}/entries/{entryId}/description reads (UC-033).
type describeEntryRequest struct {
	Description string `json:"description"`
}

// describe changes an entry's description, allowed even once it is approved (AC-50.2, BR-11): notYourEntry (403), invalidDescription (400).
// The entry is read again inside the change, so an approval made meanwhile is kept. Its line is written whether or not anything changed, as
// .NET's AddHistory wrote it.
func (s Routes) describe(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed describeEntryRequest
	if !web.Read(w, r, &typed) {
		return
	}
	entry, found := s.entry(w, r, caller)
	if !found {
		return
	}
	if !mayHandle(entry, caller) {
		problem.Refuse(w, r, http.StatusForbidden, "notYourEntry")
		return
	}
	description := strings.TrimSpace(typed.Description)
	if tooLong(description, DescriptionMaxLength) {
		problem.Refuse(w, r, http.StatusBadRequest, "invalidDescription")
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		current, err := seenEntry(c, caller, entry.ID)
		if err != nil {
			return err
		}
		after := current
		after.Description = description
		if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
			return err
		}
		was, is := history.Changed(fields(current), fields(after))
		return c.Record(history.Update, "Entries", current.ID, was, is)
	})
}

// delete deletes an entry (UC-033): one never approved goes with all it holds, for whoever deletes entries, with the refusals of a change; an
// approved one is removed softly for whoever removes approved entries (redix-api #119). Without the permission the entry asks for, 403.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entryID := web.ID(r, "entryId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Remove(c, caller, entryID) })
}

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

// refusalOfRemove is why caller may not take entry away, nil when they may: an approved one needs RemoveApprovedEntries (redix-api #119), any
// other DeleteEntries and the entry's own rule allowing a change (BR-42). Remove refuses by it, and a row says by it whether it is removable,
// for the web's panel to ask rather than decide again (findings row 376).
func refusalOfRemove(entry store.Entry, caller access.Caller) error {
	if entry.Status == ledger.Approved {
		if !caller.Access.Holds(entry.ProjectID, access.RemoveApprovedEntries) {
			return forbidden
		}
		return nil
	}
	if !caller.Access.Holds(entry.ProjectID, access.DeleteEntries) {
		return forbidden
	}
	if status, code := refusalOfChange(entry, caller); code != "" {
		return changes.Refuse(status, code)
	}
	return nil
}

// Delete removes an entry never approved, with all it holds - its rows, its files, its decisions and what anyone was told of it - History keeping
// what it held (EntryChanges.DeleteAsync): the one way an entry goes, for its own route and a partner's delete alike.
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
func setStatus(c changes.Change, entry store.Entry, status int64, action history.Action) error {
	after := entry
	after.Status = status
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	return c.Record(action, "Entries", entry.ID, was, is)
}

// restore brings back an approved entry removed softly, approved again with all it held (redix-api #119): 404 for one not removed.
func (s Routes) restore(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entry, err := changes.Found(s.database.Queries().EntryOf(r.Context(), store.EntryOfParams{ID: web.ID(r, "entryId"), ProjectID: web.ID(r, "projectId")}))
	if err == nil && entry.Status != ledger.Removed {
		err = changes.NotFound
	}
	if err == nil {
		err = seen(r.Context(), s.database.Queries(), caller.Access, entry)
	}
	if changes.Answered(w, r, err) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return setStatus(c, entry, ledger.Approved, history.Restore) })
}

// approveEntriesRequest is the body POST /projects/{projectId}/entries/approve reads (UC-032).
type approveEntriesRequest struct {
	EntryIDs []uuid.UUID `json:"entryIds"`
}

// ApprovalFailure is an entry that could not be approved, with its reason: part of what POST /projects/{projectId}/entries/approve answers (UC-032),
// and what the web's approval says.
type ApprovalFailure struct {
	EntryID uuid.UUID `json:"entryId"`
	Code    string    `json:"code"`
}

// approvalView is what POST /projects/{projectId}/entries/approve answers (UC-032).
type approvalView struct {
	Approved []uuid.UUID       `json:"approved"`
	Failed   []ApprovalFailure `json:"failed"`
}

// approve approves the entries named, each on its own (FR-19, AC-19.2): what cannot be approved comes back by id with its reason - unknownEntry,
// entryNotPending - and nothing is approved in silence. The first expense on a supplier waiting for approval approves it too (AC-44.1).
func (s Routes) approve(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed approveEntriesRequest
	if !web.Read(w, r, &typed) {
		return
	}
	view := approvalView{}
	done := s.writer.Write(w, r, caller, func(c changes.Change) error {
		var err error
		view.Approved, view.Failed, err = ApproveEach(c, caller, typed.EntryIDs)
		return err
	})
	if done {
		web.JSON(w, r, http.StatusOK, view)
	}
}

// ApproveEach approves the entries ids name, each on its own, as approve answers them (FR-19, AC-19.2): the rule both doors call (redix-api
// #166). It is those approved, and those that could not be with their reason - unknownEntry, entryNotPending; the error is the database's.
func ApproveEach(c changes.Change, caller access.Caller, ids []uuid.UUID) ([]uuid.UUID, []ApprovalFailure, error) {
	var named, approved []uuid.UUID
	var failed []ApprovalFailure
	for _, id := range ids {
		if !slices.Contains(named, id) {
			named = append(named, id)
		}
	}
	for _, id := range named {
		entry, err := c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: id, ProjectID: c.ProjectID})
		if err == nil {
			err = seen(c.Ctx, c.Q, caller.Access, entry)
		}
		switch {
		case errors.Is(err, sql.ErrNoRows) || errors.Is(err, changes.NotFound):
			failed = append(failed, ApprovalFailure{id, "unknownEntry"})
		case err != nil:
			return nil, nil, err
		case entry.Status != ledger.PendingApproval:
			failed = append(failed, ApprovalFailure{id, "entryNotPending"})
		default:
			if err := Approve(c, entry, c.Now); err != nil {
				return nil, nil, err
			}
			approved = append(approved, id)
		}
	}
	return approved, failed, nil
}

// Approve approves entry, one waiting, as counting from approvedAt (ApprovalsEndpoints.ApproveAsync, BR-26, BR-43): its decision, its line, who
// entered it told unless they decided it themselves, and its supplier approved when it waits.
func Approve(c changes.Change, entry store.Entry, approvedAt moment.Moment) error {
	after := entry
	after.Status, after.ApprovedAt = ledger.Approved, approvedAt
	if err := c.Q.SaveEntry(c.Ctx, store.SaveEntryParams(after)); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: approvedBy, UserID: c.Actor, At: c.Now}); err != nil {
		return err
	}
	was, is := history.Changed(fields(entry), fields(after))
	if err := c.Record(history.Approve, "Entries", entry.ID, was, is); err != nil {
		return err
	}
	if entry.CreatedByUserID != c.Actor {
		if err := tell(c, entry, entry.CreatedByUserID, notifications.EntryApproved); err != nil {
			return err
		}
	}
	return approveItsSupplier(c, entry)
}

// approveItsSupplier approves the supplier of the entry - its purchase's, or its contract's contractor - when it waits (AC-44.1).
func approveItsSupplier(c changes.Change, entry store.Entry) error {
	supplierID, err := supplierIDOf(c, entry)
	if err != nil || supplierID == uuid.Nil {
		return err
	}
	after, err := c.Q.SupplierOf(c.Ctx, store.SupplierOfParams{ID: supplierID, ProjectID: c.ProjectID})
	if err != nil || after.Status != 1 {
		return err
	}
	before := after
	after.Status = 0
	if err := c.Q.SaveSupplier(c.Ctx, store.SaveSupplierParams(after)); err != nil {
		return err
	}
	return c.Record(history.Update, "Suppliers", after.ID, map[string]any{"Status": before.Status}, map[string]any{"Status": after.Status})
}

// supplierIDOf is the supplier entry names - a purchase's, or a contractor payment's contractor - read from the entry's own rows rather than
// every pending entry's facts, so approving many grows with them alone (findings row 348); uuid.Nil for an entry that names none.
func supplierIDOf(c changes.Change, entry store.Entry) (uuid.UUID, error) {
	named := entriesNamed([]store.Entry{entry})
	purchases, err := c.Q.PurchaseDetailsOf(c.Ctx, named)
	if err != nil {
		return uuid.Nil, err
	}
	if len(purchases) > 0 {
		return purchases[0].SupplierID, nil
	}
	payments, err := c.Q.PaymentDetailsOf(c.Ctx, named)
	if err != nil || len(payments) == 0 {
		return uuid.Nil, err
	}
	contract, err := c.Q.ContractOf(c.Ctx, store.ContractOfParams{ID: payments[0].ContractID, ProjectID: c.ProjectID})
	if err != nil {
		return uuid.Nil, err
	}
	return contract.SupplierID, nil
}

// rejectEntryRequest is the body POST /projects/{projectId}/entries/{entryId}/reject reads (UC-032).
type rejectEntryRequest struct {
	Reason string `json:"reason"`
}

// reject rejects an entry, saying why (AC-19.1): it returns to who entered it, to fix and send again. reasonRequired (400) for no reason or one
// past 500 characters, entryNotPending (409) for one nobody waits on.
func (s Routes) reject(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed rejectEntryRequest
	if !web.Read(w, r, &typed) {
		return
	}
	entryID := web.ID(r, "entryId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Reject(c, caller, entryID, typed.Reason) })
}

// Reject rejects the entry entryID of c's project as caller, saying why, as reject answers it (AC-19.1): the rule both doors call, the app's
// route and the web's details panel (redix-api #167). changes.NotFound for an entry caller does not see; reasonRequired (400) for no reason,
// invalidReason (400) for one too long, one word for each (redix-api #107 R4); entryNotPending (409) for one already decided.
func Reject(c changes.Change, caller access.Caller, entryID uuid.UUID, reason string) error {
	entry, err := seenEntry(c, caller, entryID)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return changes.Refuse(http.StatusBadRequest, "reasonRequired")
	}
	if tooLong(reason, ApprovalReasonMaxLength) {
		return changes.Refuse(http.StatusBadRequest, "invalidReason")
	}
	if entry.Status != ledger.PendingApproval {
		return changes.Refuse(http.StatusConflict, "entryNotPending")
	}
	if err := setStatus(c, entry, ledger.Rejected, history.Reject); err != nil {
		return err
	}
	if err := c.Q.AddDecision(c.Ctx, store.AddDecisionParams{EntryID: entry.ID, Action: rejectedBy, UserID: c.Actor, At: c.Now, Reason: reason}); err != nil {
		return err
	}
	if entry.CreatedByUserID == c.Actor {
		return nil
	}
	return tell(c, entry, entry.CreatedByUserID, notifications.EntryRejected)
}

// seenAmong is those of entries caller may see, in their order (EntriesEndpoints.SeenByAsync): a draft only for who entered it (BR-42), and
// any other only in a table they see, a partner's money in its partner's (BR-31, #184).
func (f facts) seenAmong(caller access.Caller, projectID uuid.UUID, entries []store.Entry) []store.Entry {
	var seen []store.Entry
	for _, entry := range entries {
		if (entry.Status != ledger.Draft || entry.CreatedByUserID == caller.UserID) && f.tableSeen(caller.Access, projectID, entry.ID) {
			seen = append(seen, entry)
		}
	}
	return seen
}

// entryBatch is how many entries a list reads at a time, newest first, with their facts, until it holds what it shows; its first batch is as
// many as it shows, so a page whose entries are all seen and kept reads no more (#87).
const entryBatch = 500

// newest is a moment after every entry's, where a list begins.
var newest = moment.Of(time.Date(9999, 12, 31, 0, 0, 0, 0, time.UTC))

// everyRow shows every row a list keeps.
func everyRow(Row) bool { return true }

// Listed is the entries of projectID that caller sees and query's search keeps - kinds, statuses, text, mine, from, to, number, as the app's
// list sends them - newest first from where its before begins, take of them, every one when take is 0: the list both doors show (UC-028,
// redix-app #104, redix-api #166). unknownEntry (400) for a before the project does not hold; the error is the database's otherwise.
func Listed(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values, take int) ([]Row, error) {
	start, err := startOf(ctx, read, projectID, query)
	if err != nil {
		return nil, err
	}
	return rowsOf(ctx, read, start, caller, func(store.Entry, facts) bool { return true }, searchOf(query).keeps, take)
}

// first is where a list of projectID's entries begins: before every one of them.
func first(projectID uuid.UUID) store.EntriesBeforeParams {
	return store.EntriesBeforeParams{ProjectID: projectID, CreatedAt: newest, Number: math.MaxInt64}
}

// startOf is where query's list begins: after the entry its before names, so Show more reads the next page alone (findings row 383), or first;
// unknownEntry (400) for an entry projectID does not hold. The error is the database's otherwise.
func startOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, query url.Values) (store.EntriesBeforeParams, error) {
	start := first(projectID)
	if query.Get("before") == "" {
		return start, nil
	}
	id, err := uuid.Parse(query.Get("before"))
	if err != nil {
		return start, changes.Refuse(http.StatusBadRequest, "unknownEntry")
	}
	entry, err := read.EntryOf(ctx, store.EntryOfParams{ID: id, ProjectID: projectID})
	if err != nil {
		return start, changes.Unknown(err, "unknownEntry")
	}
	start.CreatedAt, start.Number = entry.CreatedAt, entry.Number
	return start, nil
}

// rowsOf is the entries from after keep keeps of those caller sees, as the lists show them and show keeps (EntriesEndpoints.RowsAsync), newest
// first: read a batch at a time with that batch's facts, until take are kept, every one when take is 0 (#87).
func rowsOf(ctx context.Context, read *store.Queries, after store.EntriesBeforeParams, caller access.Caller, keep func(store.Entry, facts) bool, show func(Row) bool, take int) ([]Row, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: after.ProjectID, Access: caller.Access}
	known, err := sharedFactsOf(c)
	if err != nil {
		return nil, err
	}
	var views []Row
	after.Take = entryBatch
	if take > 0 {
		after.Take = int64(min(take, entryBatch))
	}
	for {
		batch, err := c.Q.EntriesBefore(c.Ctx, after)
		if err != nil || len(batch) == 0 {
			return views, err
		}
		after.CreatedAt, after.Number, after.Take = batch[len(batch)-1].CreatedAt, batch[len(batch)-1].Number, entryBatch
		rows, err := known.rowsAmong(c, caller, batch, keep)
		if err != nil {
			return nil, err
		}
		for _, view := range rows {
			if !show(view) {
				continue
			}
			views = append(views, view)
			if len(views) == take {
				return views, nil
			}
		}
	}
}

// rowsAmong is each of entries caller may see and keep keeps, as the lists show it: what it is, whether caller may change it, its files and,
// rejected, the last reason; known reads the entries' own facts first.
func (f facts) rowsAmong(c changes.Change, caller access.Caller, entries []store.Entry, keep func(store.Entry, facts) bool) ([]Row, error) {
	if err := f.readEntries(c, entries); err != nil {
		return nil, err
	}
	finished, err := c.Q.ProjectIsFinished(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	seen := f.seenAmong(caller, c.ProjectID, entries)
	rejections, err := c.Q.RejectionsOf(c.Ctx, entriesNamed(seen))
	if err != nil {
		return nil, err
	}
	lastReason := map[uuid.UUID]string{}
	for _, row := range rejections {
		lastReason[row.EntryID] = row.Reason
	}
	var rows []Row
	for _, entry := range seen {
		if !keep(entry, f) {
			continue
		}
		view := f.row(entry, caller.UserID)
		view.ChangeRefusal, view.Removable = changeRefusal(entry, caller, finished), refusalOfRemove(entry, caller) == nil
		for _, file := range f.files[entry.ID] {
			view.Files = append(view.Files, File{Role: named{file.Role, roles}.Name(), Name: file.FileName, ContentType: file.ContentType, AttachmentID: file.AttachmentID})
		}
		if entry.Status == ledger.Rejected {
			view.RejectionReason = lastReason[entry.ID]
		}
		rows = append(rows, view)
	}
	return rows, nil
}

// mine is where the caller's own entries stand, newest first (UC-030).
func (s Routes) mine(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := rowsOf(r.Context(), s.database.Queries(), first(web.ID(r, "projectId")), caller, func(entry store.Entry, _ facts) bool { return entry.CreatedByUserID == caller.UserID }, everyRow, 0)
	s.answer(w, r, views, err)
}

// row is one entry as the lists show it (findings row 201): 404 for one the caller does not see (BR-31, BR-42), or none.
func (s Routes) row(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	view, found, err := RowOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, web.ID(r, "entryId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	if !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// RowOf is the entry entryID of projectID as the lists show it, when caller sees it (BR-31, BR-42): the row the app reads and the web's details
// panel shows (findings row 201, redix-api #166); false for one they do not see, or none. The error is the database's.
func RowOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, entryID uuid.UUID) (Row, bool, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access}
	entry, err := changes.Found(read.EntryOf(ctx, store.EntryOfParams{ID: entryID, ProjectID: projectID}))
	if errors.Is(err, changes.NotFound) || entry.Status == ledger.Removed {
		return Row{}, false, nil
	}
	if err != nil {
		return Row{}, false, err
	}
	known, err := sharedFactsOf(c)
	if err != nil {
		return Row{}, false, err
	}
	rows, err := known.rowsAmong(c, caller, []store.Entry{entry}, func(store.Entry, facts) bool { return true })
	if err != nil || len(rows) == 0 {
		return Row{}, false, err
	}
	return rows[0], true, nil
}

// list is the entries of the project the caller may see, newest first (the owner, 8 Nov 2026), those a search keeps when anything narrows them
// (redix-app #104), the newest take of them when take is above 0 (redix-app #105), after the entry before names when it names one (findings row
// 383), and with attachable only those a shared file can go on (redix-app #115 D6); unknownEntry (400) for a before the project does not hold.
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	query := r.URL.Query()
	search := searchOf(query)
	attachableOnly := strings.EqualFold(query.Get("attachable"), "true")
	take, _ := strconv.Atoi(query.Get("take"))
	start, err := startOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), query)
	if err != nil {
		s.answer(w, r, nil, err)
		return
	}
	kept, err := rowsOf(r.Context(), s.database.Queries(), start, caller, func(entry store.Entry, _ facts) bool { return !attachableOnly || attachableBy(entry, caller) }, search.keeps,
		max(take, 0))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, kept)
}

// count is how many of the entries the caller sees the list's search keeps, and how many they see: the line under the filters, which the app and
// the web each ask for on its own once the list is drawn (the owner, 24 Nov 2026, findings row 337).
func (s Routes) count(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	counted, err := Counted(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, counted)
}

// Count is how many entries a search keeps of those a person sees, and how many they see: «عدد القيود: 12 من 48» (findings row 337).
type Count struct {
	Shown int `json:"shown"`
	Seen  int `json:"seen"`
}

// Counted is how many of projectID's entries caller sees query's search keeps - kinds, statuses, text, mine, from, to, number, as Listed reads
// them - and how many they see, in one read of every entry they see (findings row 337). The error is the database's.
func Counted(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller, query url.Values) (Count, error) {
	seen, err := rowsOf(ctx, read, first(projectID), caller, func(store.Entry, facts) bool { return true }, everyRow, 0)
	if err != nil {
		return Count{}, err
	}
	keeps := searchOf(query).keeps
	counted := Count{Seen: len(seen)}
	for _, row := range seen {
		if keeps(row) {
			counted.Shown++
		}
	}
	return counted, nil
}

func (s Routes) answer(w http.ResponseWriter, r *http.Request, views any, err error) {
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// read is one entry of the project with what its kind has (EntriesEndpoints.Read): 404 for one the caller may not see (BR-31), or none.
func (s Routes) read(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	_, found, err := RowOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, web.ID(r, "entryId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	if !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	s.answerView(w, r, web.ID(r, "entryId"))
}

// answerView answers the entry entryID with what its kind has.
func (s Routes) answerView(w http.ResponseWriter, r *http.Request, entryID uuid.UUID) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	entry, err := c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: entryID, ProjectID: c.ProjectID})
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	known, err := factsOf(c, []store.Entry{entry})
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, known.view(entry))
}

// pending is what waits for a decision in the project, oldest first, each with its file when it has one (AC-18.1).
func (s Routes) pending(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := PendingOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// PendingOf is what waits for a decision in projectID that caller sees, oldest first, as pending answers it (AC-18.1): the rule both doors
// call, the app's route and the web's Approvals (redix-api #167). The error is the database's.
func PendingOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, caller access.Caller) ([]Pending, error) {
	c := changes.Change{Ctx: ctx, Q: read, ProjectID: projectID, Access: caller.Access}
	waiting, err := c.Q.PendingEntriesOf(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	known, err := factsOf(c, waiting)
	if err != nil {
		return nil, err
	}
	var views []Pending
	for _, entry := range waiting {
		if known.tableSeen(caller.Access, c.ProjectID, entry.ID) {
			views = append(views, known.pending(entry))
		}
	}
	return views, nil
}
