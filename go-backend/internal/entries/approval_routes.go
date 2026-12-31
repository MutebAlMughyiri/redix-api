// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// mapApprovals routes the entries waiting for approval: listing and counting them, approving and rejecting them.
func (s Routes) mapApprovals(router *web.Router, gate *access.Gate) {
	// Lists the entries waiting for approval, oldest first, each with its file when it has one, a page at a time after the entry before names, take
	// of them; filter keeps the purchases or the contractorPayments, entry the one entry a notification opens, and text those whose number, table,
	// supplier, author, account, description or amount holds it.
	router.Handle("GET", projectPath+"/entries/pending", gate.Needs(access.SeeApprovals, s.pending))
	// Counts the entries waiting for approval that the caller sees, all of them and each kind Approvals' filter keeps: Approvals' filter says it
	// beside its name.
	router.Handle("GET", projectPath+"/entries/pending/count", gate.Needs(access.SeeApprovals, s.pendingCount))
	// Approves the entries named, each on its own. Each one that cannot be approved comes back by id with its reason, unknownEntry or
	// entryNotPending.
	router.Handle("POST", projectPath+"/entries/approve", gate.Changes(access.ApproveEntries, s.approve))
	// Rejects an entry with a reason; it returns to whoever entered it, to fix and send again.
	router.Handle("POST", projectPath+"/entries/{entryId:guid}/reject", gate.Changes(access.RejectEntries, s.reject))
}

// pending is a page of what waits for a decision in the project, oldest first, each with its file when it has one (AC-18.1), what its filter
// and search keep (redix-api #235).
func (s Routes) pending(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := PendingOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller)
	paging.Answer(w, r, caller.Paging, PendingKept(views, r.URL.Query()), err)
}

// pendingCount is how many entries wait for a decision in the project that the caller sees, all of them and each kind Approvals' filter keeps
// (redix-api #235 D7).
func (s Routes) pendingCount(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	counted, err := PendingCountOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller)
	web.Reply(w, r, counted, err)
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

// reject rejects an entry, saying why (AC-19.1): it returns to who entered it, to fix and send again. reasonRequired (400) for no reason,
// invalidReason (400) for one past 500 characters, entryNotPending (409) for one nobody waits on.
func (s Routes) reject(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var typed rejectEntryRequest
	if !web.Read(w, r, &typed) {
		return
	}
	entryID := web.ID(r, "entryId")
	s.writer.Done(w, r, caller, func(c changes.Change) error { return Reject(c, caller, entryID, typed.Reason) })
}
