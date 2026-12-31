// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package suppliers draws Suppliers: the register and its search, a supplier in the details panel, New supplier, Edit, Disable and Enable, in the
// web's shell (findings row 779, place 5).
package suppliers

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/supplier/{id}", s.WorkingIn("suppliers", s.supplierDetailsPanel))
	mux.HandleFunc("GET /details/supplier/new", s.Working(s.newSupplierForm))
	mux.HandleFunc("POST /supplier", s.Working(s.keepSupplier(newSupplier)))
	for _, action := range supplierActions {
		mux.HandleFunc("POST /supplier/{id}/"+action.path, s.Working(s.keepSupplier(action)))
	}
	s.Contents["suppliers"] = s.suppliersTab
	s.Nexts["suppliers"] = s.suppliersNext
}
