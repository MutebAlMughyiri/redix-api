// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package registration draws Register new project and Registered projects, with Approve and Reject, in the web's shell (findings row 779, place 5).
package registration

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("POST /register", s.Working(s.register))
	mux.HandleFunc("POST /register/units", s.registerUnits)
	mux.HandleFunc("GET /details/registered/{id}/reject", s.Working(s.rejectProjectDialog))
	for _, action := range panelActions {
		mux.HandleFunc("POST /registered/{id}/"+action.path, s.Working(s.decideRegistered(action)))
	}
	s.Contents["registered"] = s.registeredTab
	s.Contents["registerProject"] = s.registerTab
	s.Nexts["registered"] = s.registeredNext
}
