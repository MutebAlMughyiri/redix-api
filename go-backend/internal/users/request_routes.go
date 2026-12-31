// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package users

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// mapRequests routes the requests: the person's own, and the managers' list and decisions. A finished project takes them as it takes its users
// and their permissions: who reads it may still change (findings row 289, the owner, 1 Dec 2026).
func (u Routes) mapRequests(router *web.Router, gate *access.Gate) {
	const requests = "/projects/{projectId:guid}/permission-requests"
	// Reads the caller's latest permission request in the project, waiting or decided, as a list of one; empty when they never asked.
	router.Handle("GET", requests+"/mine", gate.Needs(access.ReadProject, u.myRequest))
	// Asks for permissions in the project, replacing the caller's waiting request, and tells whoever approves permission requests.
	router.Handle("POST", requests, gate.Needs(access.ReadProject, u.ask))
	// Withdraws the caller's waiting permission request.
	router.Handle("DELETE", requests+"/mine", gate.Needs(access.ReadProject, u.withdraw))
	// Lists the permission requests waiting in the project, oldest first, each with who asked.
	router.Handle("GET", requests, gate.Needs(access.SeePermissionRequests, u.waitingRequests))
	// Approves a waiting permission request, giving what it asks; the project keeps at least one manager of its people.
	router.Handle("POST", requests+"/{requestId:guid}/approve", gate.Needs(access.ApprovePermissionRequests, u.approve))
	// Rejects a waiting permission request with a reason, changing no permission; the person who asked is told.
	router.Handle("POST", requests+"/{requestId:guid}/reject", gate.Needs(access.RejectPermissionRequests, u.reject))
}

// myRequest is the person's latest request in the project, waiting or decided, as a list of one; empty when they never asked (#112 R1).
func (u Routes) myRequest(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := MyRequestOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"), caller.UserID)
	web.Reply(w, r, views, err)
}

// askRequest is what a person sends: the permissions to give and to take, by name, and why.
type askRequest struct {
	Gives  []string `json:"gives,omitzero"`
	Takes  []string `json:"takes,omitzero"`
	Reason string   `json:"reason"`
}

// ask keeps the person's request, replacing the one waiting (D3), and tells whoever approves permission requests (R6). It asks only for what
// changes something (R10): nothingAsked for nothing, invalidPermission for a name no project permission has or for ReadProject, being in the
// project; alreadyHeld for a permission to give they hold, notHeld for one to take they lack; reasonRequired without a reason (R8).
func (u Routes) ask(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var asked askRequest
	if !web.Read(w, r, &asked) {
		return
	}
	var view RequestView
	if u.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		view, err = Ask(c, asked.Gives, asked.Takes, asked.Reason)
		return err
	}) {
		web.JSON(w, r, http.StatusCreated, view)
	}
}

// withdraw takes back the person's waiting request: 404 for none.
func (u Routes) withdraw(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Withdraw(c) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// waitingRequests is a page of the requests waiting in the project, oldest first, each with who asked (R3, redix-api #235).
func (u Routes) waitingRequests(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := WaitingRequestsOf(r.Context(), u.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, views, err)
}

// approve applies a waiting request through the path ticking takes, so the last manager keeps managing (R4, BR-29: lastManager, 409); what no
// longer changes anything is left (R11). The person is told (R6). 404 for no request waiting in the project.
func (u Routes) approve(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Approve(c, web.ID(r, "requestId")) }) {
		w.WriteHeader(http.StatusOK)
	}
}

// rejectRequest is a rejection's reason.
type rejectRequest struct {
	Reason string `json:"reason"`
}

// reject refuses a waiting request with its reason (R8), changing no permission; the person is told (R6).
func (u Routes) reject(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var rejection rejectRequest
	if !web.Read(w, r, &rejection) {
		return
	}
	if u.writer.Write(w, r, caller, func(c changes.Change) error { return Reject(c, web.ID(r, "requestId"), rejection.Reason) }) {
		w.WriteHeader(http.StatusOK)
	}
}
