// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package apidoc serves the API's OpenAPI document, which cmd/openapi generates from the code, and Swagger UI to read every route and try it, in
// Dev and QA only, never in production (redix-api #142 R2, R4).
package apidoc

//go:generate go run ../../cmd/openapi

import (
	_ "embed"
)

//go:embed openapi.json
var document []byte

//go:embed swagger.html
var page []byte
