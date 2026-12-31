// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package paymentmethods draws Payment methods: the list, a method in the details panel, New payment method, Rename, Disable, Enable and Delete, in
// the web's shell (findings row 779, place 5).
package paymentmethods

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/payment-method/{id}", s.WorkingIn("paymentMethods", s.methodDetails))
	mux.HandleFunc("POST /payment-method/new/add", s.Working(s.keepMethod(newMethod)))
	for _, action := range panelActions {
		mux.HandleFunc("POST /payment-method/{id}/"+action.path, s.Working(s.keepMethod(action)))
	}
	s.Contents["paymentMethods"] = s.paymentMethodsTab
}
