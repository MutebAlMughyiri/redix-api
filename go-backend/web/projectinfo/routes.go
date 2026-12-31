// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package projectinfo draws More info: the project's facts, units and description, and the forms that change them, in the web's shell (findings row
// 779, place 5).
package projectinfo

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// site draws these pages, on the shell's site.
type site struct{ shell.Site }

// Map draws these pages on mux, and their tabs into shared.
func Map(mux *http.ServeMux, shared shell.Site) {
	s := site{shared}
	mux.HandleFunc("GET /details/project-info/{asking}", s.Working(s.projectInfoDetails))
	mux.HandleFunc("POST /project-info/{asking}", s.Working(s.keepProjectInfo))
	s.Contents["projectInfo"] = s.projectInfoTab
}
