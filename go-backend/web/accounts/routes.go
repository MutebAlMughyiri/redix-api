// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package accounts draws Accounts: the last count's card, the accounts by type, an account in the details panel, Transfer and Update the actual
// balances, in the web's shell (findings row 779, place 5).
package accounts

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/account/{id}", s.WorkingIn("accounts", s.accountDetails))
	for _, action := range panelActions {
		mux.HandleFunc("POST /account/{id}/"+action.path, s.Working(s.accountAction(action)))
	}
	mux.HandleFunc("GET /details/account/new", s.Working(s.newAccountForm))
	mux.HandleFunc("POST /account", s.Working(s.keepAccount))
	mux.HandleFunc("POST /account/{id}/edit", s.Working(s.keepAccount))
	mux.HandleFunc("GET /details/transfer", s.Working(s.transferDetails))
	mux.HandleFunc("POST /transfer", s.InProjectForm(s.transfer))
	mux.HandleFunc("GET /count-figures", s.Working(s.countFigures))
	mux.HandleFunc("POST /count", s.InProjectForm(s.keepCount))
	s.Contents["accounts"] = s.accountsTab
	s.Contents["reconcile"] = s.countTab
}
