// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package settings draws Settings' dialogs: My name and mobile, My email, Number of rows, the email of each kind of notification, and the
// appearance, in the web's shell (findings row 779, place 5).
package settings

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /theme/{theme}", s.chooseTheme)
	mux.HandleFunc("GET /details/my-details", s.Working(s.myDetailsDialog))
	mux.HandleFunc("POST /my-details", s.Working(s.keepMyDetails))
	mux.HandleFunc("GET /details/number-of-rows", s.Working(s.numberOfRowsDialog))
	mux.HandleFunc("POST /number-of-rows", s.Working(s.keepNumberOfRows))
	mux.HandleFunc("GET /details/my-email", s.Working(s.myEmailDialog))
	mux.HandleFunc("POST /my-email", s.Working(s.askToConfirmEmail))
	mux.HandleFunc("POST /my-email/confirm", s.Working(s.confirmEmail))
	mux.HandleFunc("GET /details/emails", s.Working(s.emailsDialog))
	mux.HandleFunc("POST /emails", s.Working(s.keepEmails))
}
