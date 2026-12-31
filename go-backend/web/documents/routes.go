// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package documents draws Documents: the list by group, a document's panel, Add document and Remove, in the web's shell (findings row 779, place
// 5).
package documents

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/document/{id}", s.WorkingIn("documents", s.documentDetails))
	mux.HandleFunc("POST /document/new/add", s.Working(s.addDocument))
	mux.HandleFunc("POST /document/{id}/remove", s.Working(s.removeDocument))
	s.Contents["documents"] = s.documentsTab
	s.Nexts["documents"] = s.documentsNext
}
