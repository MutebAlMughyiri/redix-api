// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package documents keeps a project's documents (UC-064): the manager keeps any file under a name, in a group when he gives one, and everyone who
// reads the project opens them through the attachment store (redix-api #140).
package documents

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history/historyaction"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/moment"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
	"github.com/google/uuid"
)

// The limits of a document (NameMaxLength, GroupMaxLength): the API's checks, and the numbers the web's fields hold the browser to and
// the app reads (redix-api #107 R8).
const (
	NameMaxLength  = 200
	GroupMaxLength = 100
)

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

// Key names a file on a page, as the next page's before names it (redix-api #235 R2).
func (v View) Key() string { return v.ID.String() }

// Groups are the groups views are in, each once, in their order, which Add document offers, on the phone and on the web (UC-064, redix-api #235
// D4): a picker, so whole, while the documents are answered a page at a time.
func Groups(views []View) []string {
	groups := []string{}
	for _, view := range views {
		if view.Group != "" && !slices.Contains(groups, view.Group) {
			groups = append(groups, view.Group)
		}
	}
	return groups
}

// Searched is what Documents' search keeps of views, in their order: those whose name, group or file name holds text as spelling reads it
// (FR-43), every one while nothing is typed. The rule both doors call, the app's route and the web's Documents (redix-api #235 D7).
func Searched(views []View, text string) []View {
	return slices.DeleteFunc(slices.Clone(views), func(view View) bool { return !spelling.Holds(text, 0, view.Name, view.Group, view.FileName) })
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

// Add keeps the written file as a document of c's project under name and group, each trimmed, through the attachment store; the document's
// id. invalidName for a name empty or past 200 letters, invalidGroup past 100, fileTooLarge past 25 MB (400)
// (UC-064); a file already a document may be kept again under another name (redix-api #107 D1).
func Add(c changes.Change, written attachments.Written, name, group string) (uuid.UUID, error) {
	name, group = strings.TrimSpace(name), strings.TrimSpace(group)
	if name == "" || utf8.RuneCountInString(name) > NameMaxLength {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidName")
	}
	if utf8.RuneCountInString(group) > GroupMaxLength {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, "invalidGroup")
	}
	attachment, _, err := written.Keep(c, true)
	if err != nil {
		return uuid.Nil, err
	}
	document := store.Document{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, AttachmentID: attachment.ID, Name: name, GroupName: group, UploadedByUserID: c.Actor,
		UploadedAt: c.Now}
	if err := c.Q.AddDocument(c.Ctx, store.AddDocumentParams(document)); err != nil {
		return uuid.Nil, err
	}
	return document.ID, c.Record(historyaction.Create, "Documents", document.ID, nil, fields(document))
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
