// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// mapJoins routes the join requests: the person's own, open to any session since they hold nothing in the project yet, and the managers' list
// and decisions. A finished project takes them, its records staying readable (G1).
func (u Routes) mapJoins(router *web.Router, gate *access.Gate) {
	// Asks to join the project whose UUID is sent, replacing the caller's request waiting there, and tells whoever approves join requests.
	router.Handle("POST", "/join-requests", gate.SignedIn(u.askToJoin))
	// Lists the caller's join requests waiting or rejected, newest first, each naming no project, a page at a time after the one before names, take of them.
	router.Handle("GET", "/join-requests/mine", gate.SignedIn(u.myJoinRequests))
	// Withdraws the caller's waiting join request, or dismisses their rejected one.
	router.Handle("DELETE", "/join-requests/{requestId:guid}", gate.SignedIn(u.removeJoinRequest))
	const joins = "/projects/{projectId:guid}/join-requests"
	// Lists the join requests waiting in the project, oldest first, each with who asks, a page at a time after the one before names, take of them.
	router.Handle("GET", joins, gate.Needs(access.SeeJoinRequests, u.waitingJoins))
	// Lets in the person whose join request waits, holding ReadProject and the permissions, tables and role name ticked; the person is told.
	router.Handle("POST", joins+"/{requestId:guid}/approve", gate.Needs(access.ApproveJoinRequests, u.approveJoin))
	// Rejects a waiting join request with a reason; the person is told, naming no project.
	router.Handle("POST", joins+"/{requestId:guid}/reject", gate.Needs(access.RejectJoinRequests, u.rejectJoin))
}

// askToJoin keeps the person's request to join the project they named (R1) and answers it with 201.
func (u Routes) askToJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var asked askToJoinRequest
	if !web.Read(w, r, &asked) {
		return
	}
	var view JoinRequestView
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) (err error) {
		view, err = AskToJoin(c, asked.ProjectID)
		return err
	})) {
		web.JSON(w, r, http.StatusCreated, view)
	}
}

// myJoinRequests is a page of the person's join requests waiting or rejected, newest first (D4, redix-api #235).
func (u Routes) myJoinRequests(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := JoinRequestsOf(r.Context(), u.database.Queries(), caller.UserID)
	paging.Answer(w, r, caller.Paging, views, err)
}

// removeJoinRequest withdraws the person's waiting join request or dismisses their rejected one: 404 for none of theirs.
func (u Routes) removeJoinRequest(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	requestID := web.ID(r, "requestId")
	if !changes.Answered(w, r, u.writer.Run(r.Context(), uuid.Nil, caller, func(c changes.Change) error { return RemoveJoinRequest(c, requestID) })) {
		w.WriteHeader(http.StatusOK)
	}
}

// waitingJoins is a page of the join requests waiting in the project, oldest first, each with who asks (R13, redix-api #235).
func (u Routes) waitingJoins(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := WaitingJoinsOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, views, err)
}

// approveJoin lets in the person whose request waits, holding what was ticked (D2).
func (u Routes) approveJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var ticks Ticks
	if !web.Read(w, r, &ticks) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return ApproveJoin(c, web.ID(r, "requestId"), ticks) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// rejectJoin refuses a waiting join request with its reason; the person is told, naming no project (G6).
func (u Routes) rejectJoin(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var rejection rejectRequest
	if !web.Read(w, r, &rejection) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return RejectJoin(c, web.ID(r, "requestId"), rejection.Reason) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// askToJoinRequest is the UUID a person typed or pasted.
type askToJoinRequest struct {
	ProjectID string `json:"projectId"`
}
