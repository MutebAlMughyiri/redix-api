// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package histories draws the histories: the project's, My history, the approval history and the account history, in the web's shell (findings row
// 779, place 5).
package histories

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /approval-history", s.historyMore("approvalHistory", s.approvalHistoryOf))
	mux.HandleFunc("GET /account-history", s.historyMore("accountHistory", s.accountHistoryOf))
	mux.HandleFunc("GET /project-history", s.historyMore("projectHistory", s.projectHistoryOf))
	mux.HandleFunc("GET /my-history", s.historyMore("myHistory", s.myHistoryOf))
	s.Contents["projectHistory"] = s.projectHistoryTab
	s.Contents["myHistory"] = s.myHistoryTab
	s.Contents["accountHistory"] = s.accountHistoryTab
	s.Contents["approvalHistory"] = s.approvalHistoryTab
}
