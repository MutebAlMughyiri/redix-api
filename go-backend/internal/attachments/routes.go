// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package attachments

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes keeps a project's files.
type Routes struct {
	database db.DB
	writer   changes.Writer
	folder   string
	links    Links
}

// Map routes the files: reading one for whoever reads the project and sees its table, keeping an entry's for whoever attaches invoices, and a
// document's for whoever attaches a contract's documents or adds the project's (redix-api #208 D5).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock, folder string, links Links) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}, folder: folder, links: links}
	// Opens the file a signed link names, with no sign-in; a link expired, changed or never made is not found.
	router.Handle("GET", "/files/{link}", s.readByLink)
	const project = "/projects/{projectId:guid}"
	// Downloads a file of the project under its name.
	router.Handle("GET", project+"/attachments/{attachmentId:guid}", gate.Needs(access.ReadProject, s.read))
	// Uploads an entry's file, an invoice or a receipt, and answers it as kept. The same file from the same person answers the one already kept
	// (200), so a retried upload keeps it once; a new one answers 201.
	router.Handle("POST", project+"/attachments", gate.Changes(access.AttachInvoices, s.upload(false)))
	// Uploads a document's file, of any kind, and answers it as kept. The same file from the same person answers the one already kept (200), so a
	// retried upload keeps it once; a new one answers 201.
	router.Handle("POST", project+"/attachments/document", gate.Changes(access.ReadProject, keepsDocuments(s.upload(true))))
}

// keepsDocuments lets next answer whoever may attach a contract's documents or add the project's, the two forms the document upload serves
// (redix-api #208 D5); 403 for anyone else.
func keepsDocuments(next access.Handler) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		projectID := web.ID(r, "projectId")
		if !caller.Access.Holds(projectID, access.AttachContractDocuments) && !caller.Access.Holds(projectID, access.AddDocuments) {
			problem.Status(w, r, http.StatusForbidden)
			return
		}
		next(w, r, caller)
	}
}

// read is the file of an attachment of the project under its own name, as seenAttachment finds it.
func (s Routes) read(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	attachment, err := seenAttachment(r.Context(), s.database.Queries(), caller.Access, web.ID(r, "projectId"), web.ID(r, "attachmentId"))
	s.send(w, r, attachment, err)
}

// ByLink is the handler that opens the file a signed link names, as GET /files/{link} answers it: the one handler both doors serve that path
// with, the API's and the web's, so a receipt's link in a report's workbook opens from wherever the workbook was taken (the owner, 23 Nov 2026,
// redix-api #171).
func ByLink(database db.DB, folder string, links Links) http.HandlerFunc {
	return Routes{database: database, folder: folder, links: links}.readByLink
}

// readByLink is the file a signed link opens, with no sign-in (the owner, 16 Nov 2026); 404 for a link expired, changed or never made.
func (s Routes) readByLink(w http.ResponseWriter, r *http.Request) {
	attachment, err := s.database.Queries().AttachmentWithID(r.Context(), s.links.AttachmentOf(r.PathValue("link")))
	s.send(w, r, attachment, err)
}

// send sends the attachment's file under its own name; 404 when it was not found, or its file is not kept.
func (s Routes) send(w http.ResponseWriter, r *http.Request, attachment store.Attachment, err error) {
	attachment, content, err := fileOf(s.folder, attachment, err)
	if !changes.Answered(w, r, err) {
		web.SendFile(w, attachment.ContentType, attachment.FileName, content)
	}
}

// view is an attachment as the app shows it.
type view struct {
	ID          uuid.UUID `json:"id"`
	FileName    string    `json:"fileName"`
	ContentType string    `json:"contentType"`
	SizeBytes   int64     `json:"sizeBytes"`
}

// upload keeps a file, and answers it: an entry's, or with anyFile a document's, refused as Keep says (400). The same file from the same person
// answers the one already kept (200), so a retried upload keeps it once (UC-029); a new one answers 201.
func (s Routes) upload(anyFile bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		content, name, ok := Sent(w, r)
		if !ok {
			return
		}
		written, err := Write(s.folder, web.ID(r, "projectId"), content, name)
		defer written.Forget()
		if changes.Answered(w, r, err) {
			return
		}
		var kept store.Attachment
		isNew := false
		done := s.writer.Write(w, r, caller, func(c changes.Change) error {
			kept, isNew, err = written.Keep(c, anyFile)
			return err
		})
		if !done {
			return
		}
		answer := view{ID: kept.ID, FileName: kept.FileName, ContentType: kept.ContentType, SizeBytes: kept.SizeBytes}
		if !isNew {
			web.JSON(w, r, http.StatusOK, answer)
			return
		}
		w.Header().Set("Location", "/projects/"+kept.ProjectID.String()+"/attachments/"+kept.ID.String())
		web.JSON(w, r, http.StatusCreated, answer)
	}
}
