// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package documents keeps a project's documents (UC-064): the manager keeps any file under a name, in a group when he gives one, and everyone who
// reads the project opens them through the attachment store (DocumentsEndpoints, redix-api #140).
package documents

import (
	"context"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// The limits of a document (Document.NameMaxLength, GroupMaxLength): the API's checks, and the numbers the web's fields hold the browser to and
// the app reads (redix-api #107 R8).
const (
	NameMaxLength  = 200
	GroupMaxLength = 100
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
	// Lists the project's documents: those in no group first, then each group, newest first within each.
	router.Handle("GET", documents, gate.Needs(access.SeeDocuments, s.list))
	// Adds a file of any kind as a document of the project, under its name and group.
	router.Handle("POST", documents, gate.Changes(access.AddDocuments, s.add))
	// Takes a document off the project's list; its file is kept.
	router.Handle("DELETE", documents+"/{documentId:guid}", gate.Changes(access.DeleteDocuments, s.remove))
}

// View is a document as Documents lists it, part of what GET /projects/{projectId}/documents answers (UC-064).
type View struct {
	ID           uuid.UUID     `json:"id"`
	Name         string        `json:"name"`
	Group        string        `json:"group"`
	AttachmentID uuid.UUID     `json:"attachmentId"`
	FileName     string        `json:"fileName"`
	ContentType  string        `json:"contentType"`
	UploadedAt   moment.Moment `json:"uploadedAt"`
}

// list is the project's documents: those in no group first, then each group in order, newest first within each.
func (s Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// ListOf is projectID's documents: those in no group first, then each group in order, newest first within each (UC-064).
func ListOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]View, error) {
	rows, err := read.DocumentsOf(ctx, projectID)
	var views []View
	for _, row := range rows {
		views = append(views, View{ID: row.ID, Name: row.Name, Group: row.GroupName, AttachmentID: row.AttachmentID, FileName: row.FileName, ContentType: row.ContentType,
			UploadedAt: row.UploadedAt})
	}
	return views, err
}

type idView struct {
	ID uuid.UUID `json:"id"`
}

func fields(document store.Document) map[string]any {
	return map[string]any{"ProjectId": document.ProjectID, "AttachmentId": document.AttachmentID, "Name": document.Name, "Group": document.GroupName,
		"UploadedByUserId": document.UploadedByUserID, "UploadedAt": document.UploadedAt}
}

// add keeps a file of any kind as a document of the project under its name and group: invalidName for a name empty or past 200 letters,
// invalidGroup past 100, fileTooLarge past 25 MB (400). One file may be kept as two documents (the owner, 24 Nov 2026, redix-api #107 D1).
func (s Routes) add(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	content, fileName, ok := attachments.Sent(w, r)
	if !ok {
		return
	}
	var documentID uuid.UUID
	added := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		documentID, err = Add(c, s.folder, content, fileName, r.FormValue("name"), r.FormValue("group"))
		return err
	})
	if added {
		web.JSON(w, r, http.StatusOK, idView{documentID})
	}
}

// Add keeps content, sent as fileName, as a document of c's project under name and group, each trimmed, its file through the attachment store
// under folder; the document's id. invalidName for a name empty or past 200 letters, invalidGroup past 100, fileTooLarge past 25 MB (400)
// (UC-064); a file already a document may be kept again under another name (redix-api #107 D1).
func Add(c changes.Change, folder string, content []byte, fileName, name, group string) (uuid.UUID, error) {
	name, group = strings.TrimSpace(name), strings.TrimSpace(group)
	if name == "" || utf8.RuneCountInString(name) > NameMaxLength {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidName")
	}
	if utf8.RuneCountInString(group) > GroupMaxLength {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidGroup")
	}
	attachment, _, err := attachments.Keep(c, folder, content, fileName, true)
	if err != nil {
		return uuid.Nil, err
	}
	document := store.Document{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, AttachmentID: attachment.ID, Name: name, GroupName: group, UploadedByUserID: c.Actor,
		UploadedAt: c.Now}
	if err := c.Q.AddDocument(c.Ctx, store.AddDocumentParams(document)); err != nil {
		return uuid.Nil, err
	}
	return document.ID, c.Record(history.Create, "Documents", document.ID, nil, fields(document))
}

// remove takes a document off the project's list; its file stays in the attachment store, which never deletes (NFR-11). 404 for one outside the
// project.
func (s Routes) remove(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	documentID := web.ID(r, "documentId")
	if s.writer.Write(w, r, caller, func(c changes.Change) error { return Remove(c, documentID) }) {
		web.JSON(w, r, http.StatusOK, idView{documentID})
	}
}

// Remove takes documentID off c's project's list; its file stays in the attachment store, which never deletes (NFR-11). 404 for one outside the
// project (UC-064).
func Remove(c changes.Change, documentID uuid.UUID) error {
	document, err := changes.Found(c.Q.DocumentOf(c.Ctx, store.DocumentOfParams{ID: documentID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	return c.Remove("Documents", document.ID, fields(document), func() error { return c.Q.RemoveDocument(c.Ctx, document.ID) })
}
