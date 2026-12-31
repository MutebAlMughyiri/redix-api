// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package legal

import "github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"

// Map routes GET /privacy and GET /terms, open with no session.
func Map(router *web.Router) {
	// The privacy policy, open to anyone.
	router.Handle("GET", "/privacy", Privacy())
	// The terms of use, open to anyone.
	router.Handle("GET", "/terms", Terms())
}
