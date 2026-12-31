// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package web is REDIX's web front end, the second door into the same rules (redix-api #80, #161): pages this binary draws inside one shell, the
// base design the owner approved on 21 Nov 2026, each calling the owner the app's route calls. Every web file lives in this folder: the shell in
// shell, each feature's pages in a folder of its own named for it (findings row 779, place 5), and here the routes drawing them all on one site;
// the backend's packages hold none (#161 S14).
package web

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/accounts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/approvals"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/documents"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/histories"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/home"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/notifications"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/paymentmethods"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/projectfiles"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/projectinfo"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/registration"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/reports"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/settings"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/suppliers"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/users"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/vat"
)

// Routes is every page of the web, the shell's own and each feature's, on one site, behind Go's own cross-origin check, which refuses a form
// another site posts (#161 R17).
func Routes(parts shell.Parts) http.Handler {
	s := shell.NewSite(parts)
	mux := http.NewServeMux()
	shell.Map(mux, s)
	home.Map(mux, s)
	entries.Map(mux, s)
	approvals.Map(mux, s)
	accounts.Map(mux, s)
	suppliers.Map(mux, s)
	contracts.Map(mux, s)
	reports.Map(mux, s)
	vat.Map(mux, s)
	documents.Map(mux, s)
	projectfiles.Map(mux, s)
	histories.Map(mux, s)
	users.Map(mux, s)
	structure.Map(mux, s)
	paymentmethods.Map(mux, s)
	projectinfo.Map(mux, s)
	registration.Map(mux, s)
	notifications.Map(mux, s)
	settings.Map(mux, s)
	return http.NewCrossOriginProtection().Handler(mux)
}
