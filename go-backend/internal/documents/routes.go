// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package documents

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes keeps a project's documents.
type Routes struct {
	database db.DB
	writer   changes.Writer
	folder   string
}

// Map routes the documents, each action for whoever holds its own permission (redix-api #208 R3), a change in a project not finished (AC-04.1).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, folder string) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, folder: folder}
	const documents = "/projects/{projectId:guid}/documents"
	// Lists the project's documents: those in no group first, then each group, newest first within each, a page at a time after the document
	// before names, take of them; text keeps those whose name, group or file name holds it.
	router.Handle("GET", documents, gate.Needs(access.SeeDocuments, s.list))
	// Lists the groups the project's documents are in, whole, for Add document's group field to offer (redix-api #235 D4).
	router.Handle("GET", documents+"/groups", gate.Needs(access.SeeDocuments, s.groups))
	// Adds a file of any kind as a document of the project, under its name and group.
	router.Handle("POST", documents, gate.Changes(access.AddDocuments, s.add))
	// Takes a document off the project's list; its file is kept.
	router.Handle("DELETE", documents+"/{documentId:guid}", gate.Changes(access.DeleteDocuments, s.remove))
}

// list is a page of the project's documents: those in no group first, then each group in order, newest first within each, those the search
// keeps (redix-api #235).
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	paging.Answer(w, r, caller.Paging, Searched(views, r.URL.Query().Get("text")), err)
}

// groups answers Groups of the project's documents (redix-api #235 D4).
func (s Routes) groups(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	web.Reply(w, r, Groups(views), err)
}

// add keeps a file of any kind as a document of the project under its name and group: invalidName for a name empty or past 200 letters,
// invalidGroup past 100, fileTooLarge past 25 MB (400). One file may be kept as two documents (the owner, 24 Nov 2026, redix-api #107 D1).
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	content, fileName, ok := attachments.Sent(w, r)
	if !ok {
		return
	}
	written, err := attachments.Write(s.folder, web.ID(r, "projectId"), content, fileName)
	defer written.Forget()
	if changes.Answered(w, r, err) {
		return
	}
	var documentID uuid.UUID
	added := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		documentID, err = Add(c, written, r.FormValue("name"), r.FormValue("group"))
		return err
	})
	if added {
		web.JSON(w, r, http.StatusOK, idView{documentID})
	}
}

// remove takes a document off the project's list; its file stays in the attachment store, which never deletes (NFR-11). 404 for one outside the
// project.
func (s Routes) remove(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	documentID := web.ID(r, "documentId")
	if s.writer.Write(w, r, caller, func(c changes.Change) error { return Remove(c, documentID) }) {
		web.JSON(w, r, http.StatusOK, idView{documentID})
	}
}
