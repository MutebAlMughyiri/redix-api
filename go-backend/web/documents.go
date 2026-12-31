// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/documents"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/a-h/templ"
	"github.com/google/uuid"
)

// documentsShown is Documents as the app's screen shows them (UC-064): the project's documents, those in no group first, then each group in
// order, the search typed, the project's time zone their dates are read in, and the page of what the search keeps that is drawn, with the
// group of the document before it and the mark that asks the next (redix-api #235).
type documentsShown struct {
	all         []documents.View
	text        string
	location    *time.Location
	page        []documents.View
	groupBefore string
	next        nextMark
}

// startsGroup says whether the page's document at is the first of a group, which the app heads with the group's name: a group the document
// before it, on this page or the one before, is not in.
func (s documentsShown) startsGroup(at int) bool {
	before := s.groupBefore
	if at > 0 {
		before = s.page[at-1].Group
	}
	return s.page[at].Group != "" && s.page[at].Group != before
}

// groups are the groups the documents are in, which Add document offers as the app's field does (documents.Groups).
func (s documentsShown) groups() []string { return documents.Groups(s.all) }

// documentOf is the document with documentID.
func (s documentsShown) documentOf(documentID uuid.UUID) (documents.View, bool) {
	return found(s.all, documentID, func(document documents.View) uuid.UUID { return document.ID })
}

// fileLine is what a document's row says under its name, as the app's: its file's name and the day it was kept.
func (s documentsShown) fileLine(document documents.View) string {
	return parts(document.FileName, dayText(document.UploadedAt, s.location))
}

// isPicture says whether a file of contentType is a picture, which the app shows to zoom into and a panel shows as it is.
func isPicture(contentType string) bool { return strings.HasPrefix(contentType, "image/") }

// isPDF says whether a file of contentType is a PDF, which a panel shows in a small frame, in the browser's own viewer (the owner, 23 Nov 2026).
func isPDF(contentType string) bool { return contentType == "application/pdf" }

// shownInPage says whether a file of contentType is answered for the page to show it where it stands: a JPEG or PNG picture, or a PDF. Any
// other file is answered only to keep, so a kept page or script never runs inside REDIX.
func shownInPage(contentType string) bool {
	return contentType == "image/jpeg" || contentType == "image/png" || isPDF(contentType)
}

// documentsOf is Documents with the search query typed, and the page it asks, read through the rules the app's route answers
// (documents.ListOf, documents.Searched). The error is errListChanged, or the database's.
func (s site) documentsOf(ctx context.Context, p page, query url.Values) (documentsShown, error) {
	all, err := documents.ListOf(ctx, s.Database.Queries(), p.project.ID)
	if err != nil {
		return documentsShown{}, err
	}
	shown := documentsShown{all: all, text: strings.TrimSpace(query.Get("text")), location: p.location()}
	kept := documents.Searched(all, shown.text)
	if at := slices.IndexFunc(kept, func(document documents.View) bool { return document.Key() == query.Get("before") }); at >= 0 {
		shown.groupBefore = kept[at].Group
	}
	shown.page, shown.next, err = pageIn(p.caller.Paging, kept, "documents", query)
	return shown, err
}

// documentsTab is Documents in its tab (UC-064, redix-api #175 D3), for everyone who reads the project.
func (s site) documentsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.documentsOf(r.Context(), p, r.URL.Query())
	return documentsList(p, shown), err
}

// documentsNext is Documents' page after the document the request's before names, with the search typed (redix-api #235 R5).
func (s site) documentsNext(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.documentsOf(r.Context(), p, r.URL.Query())
	return templ.Join(documentRows(p, shown), nextPageMark(shown.next, true)), err
}

// documentDetails is a document in the details panel, Remove asked first (asking=remove) as the app's swipe asks it, or Add document's form
// (id new). 403 without SeeDocuments; 404 for a document the project does not hold, or Add document without AddDocuments.
func (s site) documentDetails(w http.ResponseWriter, r *http.Request, p page) {
	adding := r.PathValue("id") == "new"
	if !p.inProject() || (adding && p.refusal(access.AddDocuments) != "") {
		http.NotFound(w, r)
		return
	}
	shown, err := s.documentsOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	if adding {
		draw(w, r, http.StatusOK, documentForm(p, shown, "", "", ""))
		return
	}
	documentID, _ := uuid.Parse(r.PathValue("id"))
	document, found := shown.documentOf(documentID)
	if !found {
		http.NotFound(w, r)
		return
	}
	draw(w, r, http.StatusOK, documentPanel(p, shown, document, said{asking: r.URL.Query().Get("asking")}))
}

// addDocument keeps Add document (POST /document/new/add): the file the form sent under its name and group, through the rule the app's route
// runs, and answers the new document's panel saying it was saved, Documents beside it; refused, the form says why in the app's words, as a form
// with no file does. 403 without AddDocuments; a finished project keeps nothing (AC-04.1).
func (s site) addDocument(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() {
		http.NotFound(w, r)
		return
	}
	if !p.may(access.AddDocuments) {
		s.forbidden(w, r, p, access.AddDocuments)
		return
	}
	content, fileName, err := attachments.FormFile(r)
	refusal, documentID := "", uuid.Nil
	switch {
	case noFileSent(err):
		refusal = "documents.fileRequired"
	case err != nil:
		failed(w, r, err)
		return
	default:
		written, wrote := attachments.Write(s.AttachmentsFolder, p.project.ID, content, fileName)
		defer written.Forget()
		err = cmp.Or(wrote, s.change(r, p, func(c changes.Change) (err error) {
			documentID, err = documents.Add(c, written, r.PostFormValue("name"), r.PostFormValue("group"))
			return err
		}))
		if refusal, err = refusalOf("documents", err); err != nil {
			failed(w, r, err)
			return
		}
	}
	shown, err := s.documentsOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	if refusal != "" {
		draw(w, r, http.StatusOK, documentForm(p, shown, r.PostFormValue("name"), r.PostFormValue("group"), refusal))
		return
	}
	document, _ := shown.documentOf(documentID)
	draw(w, r, http.StatusOK, documentPanel(p, shown, document, said{notice: "documents.saved"}), contentBeside(p, "documents", documentsList(p, shown)))
}

// removeDocument takes a document off the list (POST /document/{id}/remove) through the rule the app's route runs, and answers the panel closed
// with Documents beside it; refused, the panel says why. 403 without DeleteDocuments; 404 for a document the project does not hold; a finished
// project changes nothing (AC-04.1).
func (s site) removeDocument(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() {
		http.NotFound(w, r)
		return
	}
	if !p.may(access.DeleteDocuments) {
		s.forbidden(w, r, p, access.DeleteDocuments)
		return
	}
	shown, err := s.documentsOf(r.Context(), p, nil)
	if err != nil {
		failed(w, r, err)
		return
	}
	documentID, _ := uuid.Parse(r.PathValue("id"))
	document, found := shown.documentOf(documentID)
	if !found {
		http.NotFound(w, r)
		return
	}
	err = s.change(r, p, func(c changes.Change) error { return documents.Remove(c, documentID) })
	refusal, err := refusalOf("documents", err)
	if err != nil {
		failed(w, r, err)
		return
	}
	if refusal != "" {
		draw(w, r, http.StatusOK, documentPanel(p, shown, document, said{refusal: refusal}))
		return
	}
	if shown, err = s.documentsOf(r.Context(), p, nil); err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, contentBeside(p, "documents", documentsList(p, shown)))
}

// attachmentFile is a file the project keeps (GET /attachment/{id}), handed over under its own name through the rule the app's route reads it
// with (attachments.FileOf), for the page to show when it is a picture or a PDF (shownInPage); 404 for one of another project (BR-33), the file
// of an entry or a contract of a table the person does not see (BR-31), or one whose file is not kept.
func (s site) attachmentFile(w http.ResponseWriter, r *http.Request, p page) {
	if !p.inProject() {
		http.NotFound(w, r)
		return
	}
	attachmentID, _ := uuid.Parse(r.PathValue("id"))
	attachment, content, err := attachments.FileOf(r.Context(), s.Database.Queries(), s.AttachmentsFolder, p.caller.Access, p.project.ID, attachmentID)
	switch {
	case errors.Is(err, changes.NotFound):
		http.NotFound(w, r)
	case err != nil:
		failed(w, r, err)
	case shownInPage(attachment.ContentType):
		web.ShowFile(w, attachment.ContentType, attachment.FileName, content)
	default:
		web.SendFile(w, attachment.ContentType, attachment.FileName, content)
	}
}
