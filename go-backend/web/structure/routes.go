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
	mux.HandleFunc("GET /popup/structure/category/{id}", s.Shaper(access.SeeStructure, s.categoryPopup))
	mux.HandleFunc("GET /popup/structure/item/{id}", s.Shaper(access.SeeStructure, s.itemPopup))
	mux.HandleFunc("POST /structure/category/new/add", s.Working(s.keepStructure(newCategory)))
	mux.HandleFunc("POST /structure/item/new/add", s.Working(s.keepStructure(newItem)))
	for _, action := range categoryActions {
		mux.HandleFunc("POST /structure/category/{id}/"+action.path, s.Working(s.keepStructure(action)))
	}
	for _, action := range itemActions {
		mux.HandleFunc("POST /structure/item/{id}/"+action.path, s.Working(s.keepStructure(action)))
	}
	mux.HandleFunc("POST /structure/reorder", s.Working(s.reorderStructure))
	mux.HandleFunc("POST /structure/category/{id}/reorder", s.Working(s.reorderStructure))
	mux.HandleFunc("GET /popup/table/{item}/{id}", s.Shaper(access.SeeStructure, s.tablePopup))
	mux.HandleFunc("POST /table/{item}/new/add", s.Working(s.keepTable(newTable)))
	for _, action := range tableActions {
		mux.HandleFunc("POST /table/{item}/{id}/"+action.path, s.Working(s.keepTable(action)))
	}
	mux.HandleFunc("POST /table/{item}/reorder", s.Shaper(access.EditTables, s.reorderTables))
	mux.HandleFunc("GET /details/column/{id}", s.Shaper(access.SeeStructure, s.columnDetails))
	mux.HandleFunc("GET /popup/column/{id}", s.Shaper(access.SeeStructure, s.columnPopup))
	mux.HandleFunc("POST /column/new/add", s.Working(s.keepColumn(newColumn)))
	for _, action := range columnActions {
		mux.HandleFunc("POST /column/{id}/"+action.path, s.Working(s.keepColumn(action)))
	}
	mux.HandleFunc("POST /column/reorder", s.Shaper(access.EditColumns, s.reorderColumns))
	mux.HandleFunc("POST /column/{id}/choices/reorder", s.Shaper(access.EditColumns, s.reorderColumns))
	s.Contents["items"] = s.itemsTab
	s.Contents["columns"] = s.columnsTab
}
