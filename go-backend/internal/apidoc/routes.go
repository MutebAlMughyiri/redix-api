// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package apidoc

import "github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"

// Map routes GET /openapi/v1.json and GET /swagger (redix-api #142 R1, R2).
func Map(router *web.Router) {
	// The OpenAPI document of every route, generated from the code.
	router.Handle("GET", "/openapi/v1.json", web.Served("application/json", document))
	// Swagger UI on the document, to read every route and try it with a session's access token.
	router.Handle("GET", "/swagger", web.Served("text/html; charset=utf-8", page))
}
