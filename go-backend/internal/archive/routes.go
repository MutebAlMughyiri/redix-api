// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package archive

import (
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Routes are UC-073's: taking a project's archive and retrieving one.
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the archive, for whoever holds ArchiveProject, and the retrieve, for whoever holds RetrieveProject (redix-api #208 R3); a finished
// project is archived, never retrieved (R17).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	// Downloads the project's archive: one JSON file holding every row of the project, read at one moment, for whoever sees every table.
	router.Handle("GET", "/projects/{projectId:guid}/archive/json", gate.Needs(access.ArchiveProject, access.Whole(s.archive)))
	// Restores the project from an archive file: every table's rows replaced with the archive's, each as it was, in one transaction. With
	// preview=true it answers what it would do and changes nothing; an archive of another project or of a newer release is refused. Like the download,
	// it needs every table seen, since a retrieve replaces every entry (redix-api #225 row 585, findings row 342).
	router.Handle("POST", "/projects/{projectId:guid}/retrieve", gate.Changes(access.RetrieveProject, access.Whole(s.retrieve)))
}
