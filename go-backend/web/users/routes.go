// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package users draws the project's people: Users, New user, a person's Permissions, My permissions, Permission requests, and joining a project by
// its UUID with Join requests, in the web's shell (findings row 779, place 5).
package users

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/user/{id}", s.WorkingIn("users", s.userDetails))
	mux.HandleFunc("POST /users/new", s.InProjectForm(s.createUser))
	mux.HandleFunc("POST /user/{id}/permission/{permission}", s.Working(s.keepPermission))
	mux.HandleFunc("POST /user/{id}/tables", s.Working(s.keepTables))
	mux.HandleFunc("POST /permission-request/withdraw", s.Working(s.withdrawRequest))
	mux.HandleFunc("GET /details/permission-request", s.InProjectForm(s.askDialog))
	mux.HandleFunc("POST /permission-request", s.InProjectForm(s.sendRequest))
	mux.HandleFunc("GET /details/permission-request/{id}/reject", s.Working(s.rejectDialog))
	for _, action := range requestActions {
		mux.HandleFunc("POST /permission-request/{id}/"+action.path, s.Working(s.decideRequest(action)))
	}
	mux.HandleFunc("POST /join", s.Working(s.askToJoin))
	mux.HandleFunc("DELETE /join-request/{id}", s.Working(s.removeJoinRequest))
	mux.HandleFunc("GET /details/join-request/{id}/reject", s.Working(s.joinRejectDialog))
	mux.HandleFunc("POST /join-request/{id}/approve", s.Working(s.approveJoin))
	mux.HandleFunc("POST /join-request/{id}/reject", s.Working(s.rejectJoin))
	for _, action := range userActions {
		mux.HandleFunc("POST /user/{id}/"+action.path, s.Working(s.keepUser(action)))
	}
	s.Contents["users"] = s.usersTab
	s.Contents["newUser"] = s.newUserTab
	s.Contents["userPermissions"] = s.userPermissionsTab
	s.Contents["myPermissions"] = s.myPermissionsTab
	s.Contents["permissionRequest"] = s.askTab
	s.Contents["requests"] = s.requestsTab
	s.Contents["joinProject"] = s.joinTab
	s.Contents["joinRequests"] = s.joinRequestsTab
	s.Contents["joinRequest"] = s.joinRequestTab
	s.Nexts["joinRequests"] = s.joinRequestsNext
	s.Nexts["requests"] = s.requestsNext
}
