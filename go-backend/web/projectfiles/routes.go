// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package projectfiles draws the project's files: Export tables, Import a file, Archive and Retrieve, in the web's shell (findings row 779, place
// 5).
package projectfiles

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("POST /load-file/{step}", s.Working(s.loadFile))
	mux.HandleFunc("GET /project-file/tables", s.Working(s.tablesFile))
	mux.HandleFunc("GET /project-file/archive", s.Working(s.archiveFile))
	mux.HandleFunc("POST /retrieve/{step}", s.Working(s.retrieveArchive))
	s.Contents["loadFile"] = s.loadFileTab
	s.Contents["retrieve"] = s.retrieveTab
}
