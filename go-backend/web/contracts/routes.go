// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package contracts draws Contracts: the filters and search, a contract in the details panel, New contract, Edit, Disable and Enable, in the web's
// shell (findings row 779, place 5).
package contracts

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs and lists into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/contract/{id}", s.WorkingIn("contracts", s.contractDetails))
	mux.HandleFunc("GET /details/contract/new", s.Working(s.newContractForm))
	mux.HandleFunc("POST /contract", s.Working(s.keepContract(newContract)))
	for _, action := range contractActions {
		mux.HandleFunc("POST /contract/{id}/"+action.path, s.Working(s.keepContract(action)))
	}
	s.Contents["contracts"] = s.contractsTab
	s.Nexts["contracts"] = s.contractsNext
}
