// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package entries draws the Entries tab, an entry in the details panel and its actions, and Add entry with its quick add supplier, in the web's
// shell (findings row 779, place 5).
package entries

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/entry/{id}", s.Working(s.entryDetails))
	for _, action := range panelActions {
		mux.HandleFunc("POST /entry/{id}/"+action.path, s.Working(s.entryAction(action)))
	}
	mux.HandleFunc("POST /entry", s.Working(s.recordEntry))
	mux.HandleFunc("POST /entry/supplier", s.Working(s.quickAddSupplier))
	mux.HandleFunc("POST /entry/{id}", s.Working(s.changeEntry))
	mux.HandleFunc("GET /entry-figures", s.Working(s.entryFigures))
	mux.HandleFunc("GET /entries-count", s.Working(s.entriesCount))
	s.Contents["entries"] = s.entriesTab
	s.Contents["addEntry"] = s.addEntryTab
	s.Contents["changeEntry"] = s.changeEntryTab
	s.Nexts["entries"] = s.entriesNext
}
