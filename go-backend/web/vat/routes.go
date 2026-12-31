// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package vat draws the VAT refund page and its files, and Settings' VAT rate, in the web's shell (findings row 779, place 5).
package vat

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /vat-file/xlsx", s.Working(s.vatFile(s.vatWorkbook)))
	mux.HandleFunc("GET /vat-file/zip", s.Working(s.vatFile(s.vatFiles)))
	mux.HandleFunc("GET /details/vat-rate", s.Working(s.vatRateDialog))
	mux.HandleFunc("POST /vat-rate", s.Working(s.keepVatRate))
	s.Contents["vat"] = s.vatTab
}
