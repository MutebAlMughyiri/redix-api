// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package approvals draws Approvals: what waits, its filters and search, and Approve selected, in the web's shell (findings row 779, place 5).
package approvals

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("POST /approvals/approve", s.InProjectForm(s.approveSelected))
	s.Contents["approvals"] = s.approvalsTab
	s.Nexts["approvals"] = s.approvalsNext
}
