// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// Routes exports and imports project files.
type Routes struct {
	database db.DB
	importer Importer
	words    translations.Book
}

// Map routes the export of a project's tables, for whoever holds ExportProjectFile, and the import of a project file, for whoever holds
// ImportProjectFile (D10, redix-api #130 D2, #208 R3); a file that records rows also needs what recording them does
// (access.Access.LoadsProjectFiles, findings row 342).
func Map(router *web.Router, gate *access.Gate, database db.DB, importer Importer, words translations.Book) {
	s := Routes{database: database, importer: importer, words: words}
	// Downloads the project's setup as a project file: its columns, categories, items and tables, accounts, payment methods and approved suppliers,
	// and no entry or person.
	router.Handle("GET", "/projects/{projectId:guid}/project-file/json", gate.Needs(access.ExportProjectFile, s.export))
	// Downloads the same as a project workbook, a sheet per table headed by its columns, to fill and import (redix-api #199).
	router.Handle("GET", "/projects/{projectId:guid}/project-file/xlsx", gate.Needs(access.ExportProjectFile, s.exportWorkbook))
	// Imports a project file into the project. With preview=true it answers what it would add and changes nothing.
	router.Handle("POST", "/projects/{projectId:guid}/project-file", gate.Changes(access.ImportProjectFile, s.load))
}

// load imports a project file as Importer.Import says; ?preview=true answers what it would add, changing nothing.
func (s Routes) load(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	content, _, sent := web.Sent(w, r)
	if !sent {
		return
	}
	loaded, err := s.importer.Import(r.Context(), web.ID(r, "projectId"), caller, content, r.URL.Query().Get("preview") == "true")
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, loaded)
	}
}

// export hands over the project's tables as Export writes them.
func (s Routes) export(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	content, projectName, err := Export(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.SendFile(w, "application/json", projectName+".json", content)
	}
}

// exportWorkbook hands over the project's tables as ExportWorkbook writes them (redix-api #199 R6).
func (s Routes) exportWorkbook(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	content, projectName, err := ExportWorkbook(r.Context(), s.database.Queries(), s.words, web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.SendFile(w, statement.WorkbookType, projectName+".xlsx", content)
	}
}
