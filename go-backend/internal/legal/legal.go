// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package legal owns what REDIX says about its use and a person's data: the privacy policy and the terms of use, one copy each in Arabic and
// English, served open to anyone in every environment, since the stores link to them and a person reads them before registering
// (redix-api #143 R3, R4, Q6); and the copyright notice every source file opens with (R1, R6).
package legal

import (
	_ "embed"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

//go:embed privacy.html
var privacy []byte

//go:embed terms.html
var terms []byte

// Map routes GET /privacy and GET /terms, open with no session.
func Map(router *web.Router) {
	// The privacy policy, open to anyone.
	router.Handle("GET", "/privacy", Privacy())
	// The terms of use, open to anyone.
	router.Handle("GET", "/terms", Terms())
}

// Privacy answers the privacy policy as GET /privacy does, for the web, which serves the same one copy (redix-api #175).
func Privacy() http.HandlerFunc { return web.Served("text/html; charset=utf-8", privacy) }

// Terms answers the terms of use as GET /terms does, for the web, which serves the same one copy (redix-api #175).
func Terms() http.HandlerFunc { return web.Served("text/html; charset=utf-8", terms) }
