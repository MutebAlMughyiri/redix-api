// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package structure draws Items, Columns and a table's popup: the project's structure, in the web's shell (findings row 779, place 5).
package structure

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /popup/structure/{kind}/{id}", s.Shaper(access.SeeStructure, s.structurePopup))
	mux.HandleFunc("POST /structure/{kind}/{id}/{action}", s.Working(s.keepStructure))
	mux.HandleFunc("POST /structure/reorder", s.Working(s.reorderStructure))
	mux.HandleFunc("POST /structure/category/{id}/reorder", s.Working(s.reorderStructure))
	mux.HandleFunc("GET /popup/table/{item}/{id}", s.Shaper(access.SeeStructure, s.tablePopup))
	mux.HandleFunc("POST /table/{item}/{id}/{action}", s.Working(s.keepTable))
	mux.HandleFunc("POST /table/{item}/reorder", s.Shaper(access.EditTables, s.reorderTables))
	mux.HandleFunc("GET /details/column/{id}", s.Shaper(access.SeeStructure, s.columnDetails))
	mux.HandleFunc("GET /popup/column/{id}", s.Shaper(access.SeeStructure, s.columnPopup))
	mux.HandleFunc("POST /column/{id}/{action}", s.Working(s.keepColumn))
	mux.HandleFunc("POST /column/reorder", s.Shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("POST /column/{id}/choices/reorder", s.Shaper(access.EditColumns, s.reorderColumns))
	s.Contents["items"] = s.itemsTab
	s.Contents["columns"] = s.columnsTab
}
