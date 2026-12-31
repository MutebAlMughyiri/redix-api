// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package histories

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Routes reads the histories: the project's, the caller's own, the accounts' and the approvals'.
type Routes struct {
	database db.DB
}

// Map routes the histories, each for whoever holds its own permission (redix-api #208 R3), and «سجلي» for whoever is signed in (UC-069).
func Map(router *web.Router, gate *access.Gate, database db.DB) {
	s := Routes{database: database}
	const project = "/projects/{projectId:guid}"
	// Reads a page of the project's account history: accounts changed, transfers, entries approved, and checks. account keeps one
	// account's lines, by one person's, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/accounts/history", gate.Needs(access.SeeAccountHistory, s.accountHistory))
	// Reads a page of the project's approval history: every entry approved or rejected, by whom and when, a rejection with its reason. kind keeps one
	// kind of entry, by one person's lines, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/approvals/history", gate.Needs(access.SeeApprovalHistory, s.approvalHistory))
	// Reads a page of the project's history: every action, newest first, each only for someone who may see its record. area keeps one kind of record,
	// by one person's lines, text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", project+"/history", gate.Needs(access.SeeProjectHistory, s.projectHistory))
	// Reads a page of the caller's own history: every action under their sign-in, newest first. area keeps one kind of record, by one person's lines,
	// text those holding it, and before, the last line's id, reads the next page.
	router.Handle("GET", "/me/history", gate.SignedIn(s.myHistory))
}

// projectHistory is a page of «سجل المشروع» (UC-069 R1-R5): every action in the project, one line per request, newest first, each only for
// someone who may see its record; area keeps one kind of record, any other text every kind.
func (s Routes) projectHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := ProjectHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	web.Reply(w, r, lines, err)
}

// myHistory is a page of «سجلي» (UC-069 R6): every line of the caller's own login, whoever wrote it, newest first; what a change set shows
// only as the name, mobile and email it gave, never a code or a token. area keeps one kind, any other text every kind.
func (s Routes) myHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := MyHistoryOf(r.Context(), s.database.Queries(), caller, r.URL.Query())
	web.Reply(w, r, lines, err)
}

// accountHistory is a page of the project's account history (redix-app #89): accounts added, changed, disabled, enabled or
// deleted, a custodian changed, transfers, entries approved, a removed one left out (UC-033 D1), and checks; account keeps one account's lines, unknownAccount (400)
// for one not in the project.
func (s Routes) accountHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := AccountHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	if changes.Answered(w, r, err) {
		return
	}
	web.JSON(w, r, http.StatusOK, lines)
}

// approvalHistory is a page of the project's approval history (the owner 12 Nov 2026): every entry approved or rejected, by whom and
// when, a rejection with its reason; kind keeps the decisions on entries of one kind, any other text every kind.
func (s Routes) approvalHistory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	lines, err := ApprovalHistoryOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller, r.URL.Query())
	web.Reply(w, r, lines, err)
}
