// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/ledger"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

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
	// Lists every table the caller may record an entry in, by category and item, each with the columns its entry is asked.
	router.Handle("GET", project+"/entry-tables", reads(s.entryTables))
	// Lists the item's tables the caller sees, in its sheet's order, each with its columns and how many approved entries it holds.
	router.Handle("GET", project+"/items/{itemId:guid}/tables", reads(s.itemTables))
	manage := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageStructure, handler) }
	// Counts the tables that tick a column and the entries that hold a value in it; of one table alone when tableId names it.
	router.Handle("GET", project+"/columns/{columnId:guid}/use", gate.Needs(access.ManageStructure, s.columnUse))
	// Deletes a column from every table that ticks it, and its values from their entries.
	router.Handle("DELETE", project+"/columns/{columnId:guid}", manage(s.deleteColumn))
	// Changes a table: its name, its item, whether it is a contract, and the columns it ticks; a column unticked takes its values off the table's
	// entries.
	router.Handle("PUT", project+"/items/{itemId:guid}/tables/{tableId:guid}", manage(s.editTable))
	// Lists the project's tables by category and item, in the report's order, finished ones included; one the caller does not see is listed only to
	// whoever manages the project's people.
	router.Handle("GET", project+"/tables", reads(s.sightTables))
	// Attaches an uploaded file to an entry as its invoice or receipt, beside any it already has.
	router.Handle("POST", project+"/entries/{entryId:guid}/invoice", gate.Changes(access.RecordEntries, s.attach))
	// Reads an item's report: its tables and their entries, as the item's sheet prints them.
	router.Handle("GET", project+"/reports/items/{itemId:guid}", gate.Needs(access.SeeReports, s.itemReportRoute))
	// Reads one contract's report: its item's report holding that contract's table alone.
	router.Handle("GET", project+"/reports/contracts/{contractId:guid}", gate.Needs(access.SeeReports, s.contractReportRoute))
	// Reads a page of the project's account history: accounts changed, transfers, entries approved or reversed, and checks. account keeps one
	// account's lines, by one person's, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/accounts/history", reads(s.accountHistory))
	// Reads a page of the project's approval history: every entry approved or rejected, by whom and when, a rejection with its reason. kind keeps one
	// kind of entry, by one person's lines, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/approvals/history", gate.Needs(access.ApproveEntries, s.approvalHistory))
	// Reads a page of the project's history: every action, newest first, each only for someone who may see its record. area keeps one kind of record,
	// by one person's lines, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/history", gate.Needs(access.SeeProjectHistory, s.projectHistory))
	// Reads a page of the caller's own history: every action under their sign-in, newest first. area keeps one kind of record, by one person's lines,
	// text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", "/me/history", gate.SignedIn(s.myHistory))
	// Records an entry as a draft, or with submit true sends it for approval. The caller chooses the entry's id, so a retried send lands once.
	router.Handle("POST", project+"/entries", gate.Changes(access.ReadProject, s.record))
	// Changes an entry before it is approved, through every check a new one passes; it may move to another table.
	router.Handle("PUT", project+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.change))
	// Reads one entry of the project with everything its kind holds.
	router.Handle("GET", project+"/entries/{entryId:guid}", reads(s.read))
	// Reads one entry as the lists of entries show it.
	router.Handle("GET", project+"/entries/{entryId:guid}/row", reads(s.row))
	// Lists the caller's own entries and where each stands, newest first.
	router.Handle("GET", project+"/entries/mine", reads(s.mine))
	// Counts the entries the caller sees, and how many of them a search keeps, with the search parameters the list takes.
	router.Handle("GET", project+"/entries/count", reads(s.count))
	// Lists the project's entries the caller may see, newest first. text, from, to and number narrow it and mine keeps the caller's own; take keeps
	// that many, after the entry before names, and attachable keeps those a file can still go on.
	router.Handle("GET", project+"/entries", reads(s.list))
	// Sends a draft or a rejected entry for approval, and answers it.
	router.Handle("POST", project+"/entries/{entryId:guid}/submit", gate.Changes(access.RecordEntries, s.submit))
	// Changes an entry's description, even once it is approved.
	router.Handle("PUT", project+"/entries/{entryId:guid}/description", gate.Changes(access.RecordEntries, s.describe))
	// Deletes an entry: one never approved goes with all it holds, and an approved one is removed softly and can be restored.
	router.Handle("DELETE", project+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.delete))
	// Restores an approved entry that was removed, approved again with all it held.
	router.Handle("POST", project+"/entries/{entryId:guid}/restore", gate.Changes(access.RemoveApprovedEntries, s.restore))
	// Lists the entries waiting for approval, oldest first, each with its file when it has one.
	router.Handle("GET", project+"/entries/pending", gate.Needs(access.ApproveEntries, s.pending))
	// Approves the entries named, each on its own. Each one that cannot be approved comes back by id with its reason, unknownEntry or
	// entryNotPending.
	router.Handle("POST", project+"/entries/approve", gate.Changes(access.ApproveEntries, s.approve))
	// Rejects an entry with a reason; it returns to whoever entered it, to fix and send again.
	router.Handle("POST", project+"/entries/{entryId:guid}/reject", gate.Changes(access.ApproveEntries, s.reject))
}

// entry is the route's entry when it is the project's, not removed and of a table caller sees (Entry.OfProjectAsync, BR-33, redix-api #119,
// #106 R9): 404 otherwise.
func (s Routes) entry(w http.ResponseWriter, r *http.Request, caller access.Caller) (store.Entry, bool) {
	entry, err := seenEntry(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, caller, web.ID(r, "entryId"))
	return entry, !changes.Answered(w, r, err)
}

// submit sends a draft or a rejected entry for approval and answers it (UC-028): notYourEntry (403) for one the caller may not handle (BR-42);
// entryNotSubmittable (409) for one already sent; entryIncomplete (400) with every required column left empty under missing (FR-41).
func (s Routes) submit(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entryID := web.ID(r, "entryId")
	if s.writer.Write(w, r, caller, func(c changes.Change) error { return Submit(c, caller, entryID) }) {
		s.answerView(w, r, entryID)
	}
}

// describeEntryRequest is the body PUT /projects/{projectId}/entries/{entryId}/description reads (UC-033).
type describeEntryRequest struct {
	Description string `json:"description"`
}

// describe changes an entry's description, allowed even once it is approved (AC-50.2, BR-11): notYourEntry (403), invalidDescription (400).
// The entry is read again inside the change, so an approval made meanwhile is kept. Its line is written even when nothing changed, as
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

// entryTables is every table the caller may enter into (redix-app #84, redix-api #110), grouped by line and item in the order of the report,
// each with the keys of the columns it ticks, which its entry is asked (redix-api #196 R3).
func (s Routes) entryTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := Offered(changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}, caller.Access)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// itemTables is an item's tables in the order its sheet prints them (CategoriesEndpoints.Tables, AC-46.8), those the caller sees (BR-31), each with the
// columns it ticks and how many approved entries it holds. 404 for an item the project does not hold.
func (s Routes) itemTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId")}
	views, err := ItemTablesOf(c, web.ID(r, "itemId"), caller.Access)
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// sightTables is the project's tables as «الجداول» ticks them (#106 R4, D8, D9), by category and item, in the order of the report, each item's in the
// order its sheet prints them, finished ones included; one the caller does not see is listed only to someone who manages the people, who can then tick
// it back (G2).
func (s Routes) sightTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := SightTablesOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Access)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// projectHistory is a page of «سجل المشروع» (UC-069 R1-R5): every action in the project, one line per request, newest first, each only for
// someone who may see its record; area keeps one kind of record, any other text every kind.
func (s Routes) projectHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := ProjectHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// myHistory is a page of «سجلي» (UC-069 R6): every line of the caller's own login, whoever wrote it, newest first; what a change set shows
// only as the name, mobile and email it gave, never a code or a token. area keeps one kind, any other text every kind.
func (s Routes) myHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := MyHistoryOf(r.Context(), s.database.Queries(), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// accountHistory is a page of the project's account history (AccountHistory, redix-app #89): accounts added, changed, disabled, enabled or
// deleted, a custodian changed, transfers, entries once approved or reversed, and checks; account keeps one account's lines, unknownAccount (400)
// for one not in the project.
func (s Routes) accountHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := AccountHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if changes.Answered(w, r, err) {
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// approvalHistory is a page of the project's approval history (ApprovalHistory, the owner 12 Nov 2026): every entry approved or rejected, by whom and
// when, a rejection with its reason; kind keeps the decisions on entries of one kind, any other text every kind.
func (s Routes) approvalHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := ApprovalHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// itemReportRoute is the report of an item of the project (ItemReportEndpoints.Report): 404 for an item of another project.
func (s Routes) itemReportRoute(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
	report, err := ItemReportIn(c, web.ID(r, "itemId"))
	s.answer(w, r, report, err)
}

// contractReportRoute is the report of one contract, as the Contracts screen opens it (the owner, 12 Nov 2026): its item's report holding that
// contract's table alone; 404 for a contract of another project.
func (s Routes) contractReportRoute(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	c := changes.Change{Ctx: r.Context(), Q: s.database.Queries(), ProjectID: web.ID(r, "projectId"), Access: caller.Access}
	report, err := ContractReportOf(c, web.ID(r, "contractId"))
	s.answer(w, r, report, err)
}

// record records an entry as a draft, or sent for approval (EntryRecording.Record, UC-022): the same id from whoever recorded it answers that
// entry, so a retried upload lands once (AC-16.3, UC-029), asked inside the change so two at once cannot both record it; from anyone else
// entryExists (409), and an empty one invalidEntryId (400).
func (s Routes) record(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed Request
	if !web.Read(w, r, &typed) {
		return
	}
	var answer any
	var retried recordedView
	if s.writer.Write(w, r, caller, func(c changes.Change) error {
		earlier, err := c.Q.EntryOf(c.Ctx, store.EntryOfParams{ID: typed.ID, ProjectID: c.ProjectID})
		switch {
		case err == nil && earlier.CreatedByUserID == caller.UserID:
			retried = recordedViewOf(earlier, fixed.Counted(earlier.Amount))
			return nil
		case err != nil && !errors.Is(err, sql.ErrNoRows):
			return err
		case typed.ID == uuid.Nil:
			return changes.Refuse(http.StatusBadRequest, "invalidEntryId")
		}
		exists, err := c.Q.EntryExists(c.Ctx, typed.ID)
		if err != nil {
			return err
		}
		if exists {
			return changes.Refuse(http.StatusConflict, "entryExists")
		}
		recorded, err := kept(c, typed, store.Entry{})
		answer = recorded
		return err
	}) {
		if retried.ID != uuid.Nil {
			web.JSON(w, r, http.StatusOK, retried)
			return
		}
		w.Header().Set("Location", "/projects/"+web.ID(r, "projectId").String()+"/entries/"+typed.ID.String())
		web.JSON(w, r, http.StatusCreated, answer)
	}
}

// change changes an entry before it is approved (EntryRecording.Change, UC-033), through every check a new one passes; it may move to another
// table, of any kind: 404 for one not in the project, then the refusals of refusalOfChange.
func (s Routes) change(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed Request
	if !web.Read(w, r, &typed) {
		return
	}
	var answer any
	if s.writer.Write(w, r, caller, func(c changes.Change) error {
		changed, err := Change(c, caller, web.ID(r, "entryId"), typed)
		answer = changed
		return err
	}) {
		web.JSON(w, r, http.StatusOK, answer)
	}
}
