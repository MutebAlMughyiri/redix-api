// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Routes keeps the ledger.
type Routes struct {
	database db.DB
	writer   changes.Writer
	words    translations.Book
}

// Map routes the ledger, each action for whoever holds its own permission (redix-api #208 R3). Recording and changing an entry ask only that the
// caller reads the project, since its kind says which of RecordEntries and RecordRevenue it needs; deleting follows the entry, DeleteEntries
// before approval and RemoveApprovedEntries after it (redix-api #119).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, words translations.Book) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, words: words}
	s.mapTables(router, gate)
	s.mapEntries(router, gate)
	s.mapApprovals(router, gate)
}

// projectPath is where every route of the ledger starts: the project's own.
const projectPath = "/projects/{projectId:guid}"

// mapEntries routes an entry's life: recording it, attaching its file, reading and listing it, sending it, describing, deleting and restoring it.
func (s Routes) mapEntries(router *web.Router, gate *access.Gate) {
	// Attaches an uploaded file to an entry as its invoice or receipt, beside any it already has.
	router.Handle("POST", projectPath+"/entries/{entryId:guid}/invoice", gate.Changes(access.AttachInvoices, s.attach))
	// Records an entry as a draft, or with submit true sends it for approval. The caller chooses the entry's id, so a retried send lands once.
	router.Handle("POST", projectPath+"/entries", gate.Changes(access.ReadProject, s.record))
	// Changes an entry before it is approved, through every check a new one passes; it may move to another table.
	router.Handle("PUT", projectPath+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.change))
	// Reads one entry of the project with everything its kind holds.
	router.Handle("GET", projectPath+"/entries/{entryId:guid}", gate.Needs(access.ReadProject, s.read))
	// Reads one entry as the lists of entries show it.
	router.Handle("GET", projectPath+"/entries/{entryId:guid}/row", gate.Needs(access.ReadProject, s.row))
	// Counts the entries the caller sees, and how many of them a search keeps, with the search parameters the list takes.
	router.Handle("GET", projectPath+"/entries/count", gate.Needs(access.ReadProject, s.count))
	// Lists the project's entries the caller may see, newest first, a page at a time. text, from, to and number narrow it and mine keeps the caller's
	// own; take keeps that many, the caller's number of rows when it is not sent and pageMost at most, after the entry before names, and attachable keeps
	// those a file can still go on.
	router.Handle("GET", projectPath+"/entries", gate.Needs(access.ReadProject, s.list))
	// Sends a draft or a rejected entry for approval, and answers it.
	router.Handle("POST", projectPath+"/entries/{entryId:guid}/submit", gate.Changes(access.SendEntries, s.submit))
	// Changes an entry's description, even once it is approved.
	router.Handle("PUT", projectPath+"/entries/{entryId:guid}/description", gate.Changes(access.DescribeEntries, s.describe))
	// Deletes an entry: one never approved goes with all it holds, and an approved one is removed softly and can be restored.
	router.Handle("DELETE", projectPath+"/entries/{entryId:guid}", gate.Changes(access.ReadProject, s.delete))
	// Restores an approved entry that was removed, approved again with all it held.
	router.Handle("POST", projectPath+"/entries/{entryId:guid}/restore", gate.Changes(access.RestoreEntries, s.restore))
}

// entry is the route's entry when it is the project's, not removed and of a table caller sees (BR-33, redix-api #119,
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

// describe changes an entry's description through Describe (UC-033).
func (s Routes) describe(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed describeEntryRequest
	if web.Read(w, r, &typed) {
		entryID := web.ID(r, "entryId")
		s.writer.Done(w, r, caller, func(c changes.Change) error { return Describe(c, caller, entryID, typed.Description) })
	}
}

// delete deletes an entry (UC-033): one never approved goes with all it holds, for whoever deletes entries, with the refusals of a change; an
// approved one is removed softly for whoever removes approved entries (redix-api #119). Without the permission the entry asks for, 403.
func (s Routes) delete(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entryID := web.ID(r, "entryId")
	s.writer.Done(w, r, caller, func(c changes.Change) error {
		_, err := Remove(c, caller, entryID)
		return err
	})
}

// restore brings back an approved entry removed softly, approved again with all it held, as Restore says (redix-api #119): 404 for one not removed.
func (s Routes) restore(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	entryID := web.ID(r, "entryId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Restore(c, caller, entryID) })
}

// row is one entry as the lists show it (findings row 201): 404 for one the caller does not see (BR-31, BR-42), or none.
func (s Routes) row(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	view, found, err := RowOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, web.ID(r, "entryId"))
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	if !found {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// list is the entries of the project the caller may see, newest first (the owner, 8 Nov 2026), those a search keeps when anything narrows them
// (redix-app #104), a page of them, as many as take asks as paging.Paging.TakeOf bounds it (redix-app #105, redix-api #212 R1, R2, R6), after the
// entry before names when it names one (findings row 383), and with attachable only those a shared file can go on (redix-app #115 D6);
// listChanged (409) for a before the project does not hold (redix-api #235 D6).
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	query := r.URL.Query()
	search, err := searchOf(query)
	if err != nil {
		s.answer(w, r, nil, err)
		return
	}
	attachableOnly := strings.EqualFold(query.Get("attachable"), "true")
	start, err := startOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), query)
	if err != nil {
		s.answer(w, r, nil, err)
		return
	}
	kept, err := rowsOf(r.Context(), s.database.Queries(), start, caller, func(entry store.Entry, _ Facts) bool { return !attachableOnly || attachableBy(entry, caller) }, search.shows,
		caller.Paging.TakeOf(query))
	web.Reply(w, r, kept, err)
}

// count is how many of the entries the caller sees the list's search keeps, and how many they see: the line under the filters, which the app and
// the web each ask for on its own once the list is drawn (the owner, 24 Nov 2026, findings row 337); 400 for a filter written wrong, as the list
// refuses it (findings row 748).
func (s Routes) count(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	counted, err := Counted(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	s.answer(w, r, counted, err)
}

func (s Routes) answer(w http.ResponseWriter, r *http.Request, views any, err error) {
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// read is one entry of the project with what its kind has: 404 for one the caller may not see (BR-31, BR-42), or none.
func (s Routes) read(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	_, found, err := entrySeen(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, web.ID(r, "entryId"))
	if err != nil {
		problem.Unexpected(w, r, err)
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
		problem.Unexpected(w, r, err)
		return
	}
	known, err := FactsOf(c, []store.Entry{entry})
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	view := known.view(entry)
	if view.LastChange, err = LastChangeOf(c, entry.ID); err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	web.JSON(w, r, http.StatusOK, view)
}

// record records an entry as a draft, or sent for approval (UC-022), once, as recordOnce does: 201 with the entry recorded, 200 with the one an
// upload retried had recorded.
func (s Routes) record(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed Request
	if !web.Read(w, r, &typed) {
		return
	}
	var recorded any
	var retried recordedView
	if s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		recorded, retried, err = recordOnce(c, caller, typed)
		return err
	}) {
		if retried.ID != uuid.Nil {
			web.JSON(w, r, http.StatusOK, retried)
			return
		}
		w.Header().Set("Location", "/projects/"+web.ID(r, "projectId").String()+"/entries/"+typed.ID.String())
		web.JSON(w, r, http.StatusCreated, recorded)
	}
}

// change changes an entry before it is approved (UC-033), through every check a new one passes; it may move to another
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

// attach puts the file on the entry as attachFile does, answering where it stands. A removed entry is not found (404), as on every route of an
// entry (redix-api #119).
func (s Routes) attach(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed attachInvoiceRequest
	if !web.Read(w, r, &typed) {
		return
	}
	entry, found := s.entry(w, r, caller)
	if !found {
		return
	}
	if s.writer.Write(w, r, caller, func(c changes.Change) error { return attachFile(c, caller, entry, typed.AttachmentID) }) {
		web.JSON(w, r, http.StatusOK, statusView{ID: entry.ID, Number: entry.Number, Status: entry.Status})
	}
}
