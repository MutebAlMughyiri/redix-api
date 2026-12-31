// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/attachments"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// A file the project keeps, as every page that offers or shows one hands it over (files.templ draws it): a document's, an entry's or a
// contract's.

// isPicture says whether a file of contentType is a picture, which the app shows to zoom into and a panel shows as it is.
func isPicture(contentType string) bool { return strings.HasPrefix(contentType, "image/") }

// isPDF says whether a file of contentType is a PDF, which a panel shows in a small frame, in the browser's own viewer (the owner, 23 Nov 2026).
func isPDF(contentType string) bool { return contentType == "application/pdf" }

// shownInPage says whether a file of contentType is answered for the page to show it where it stands: a JPEG or PNG picture, or a PDF. Any
// other file is answered only to keep, so a kept page or script never runs inside REDIX.
func shownInPage(contentType string) bool {
	return contentType == "image/jpeg" || contentType == "image/png" || isPDF(contentType)
}

// attachmentFile is a file the project keeps (GET /attachment/{id}), handed over under its own name through the rule the app's route reads it
// with (attachments.FileOf), for the page to show when it is a picture or a PDF (shownInPage); 404 for one of another project (BR-33), the file
// of an entry or a contract of a table the person does not see (BR-31), or one whose file is not kept.
func (s Site) attachmentFile(w http.ResponseWriter, r *http.Request, p Page) {
	if !p.InProject() {
		http.NotFound(w, r)
		return
	}
	attachmentID, _ := uuid.Parse(r.PathValue("id"))
	attachment, content, err := attachments.FileOf(r.Context(), s.Database.Queries(), s.AttachmentsFolder, p.Caller.Access, p.Project.ID, attachmentID)
	switch {
	case errors.Is(err, changes.NotFound):
		http.NotFound(w, r)
	case err != nil:
		Failed(w, r, err)
	case shownInPage(attachment.ContentType):
		web.ShowFile(w, attachment.ContentType, attachment.FileName, content)
	default:
		web.SendFile(w, attachment.ContentType, attachment.FileName, content)
	}
}
