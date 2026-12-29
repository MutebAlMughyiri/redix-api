// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package attachments keeps a project's files and serves them only to people with access to that project (UC-021, FR-09). Each file lives outside
// the database, under the attachments folder, and is never deleted (NFR-11) (Attachment; redix-api #140).
package attachments

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// The limits of a file's name and kind (Attachment, NFR-06); its size is the config's (config.FileLimits, #97 D2).
const (
	fileNameMaxLength = 255
	pdfType           = "application/pdf"
)

// kinds are the files read from their first bytes rather than from what the sender says: a picture or a PDF.
var kinds = []struct {
	signature   []byte
	contentType string
	extension   string
}{
	{[]byte{0xFF, 0xD8, 0xFF}, "image/jpeg", ".jpg"},
	{[]byte{0x89, 0x50, 0x4E, 0x47}, "image/png", ".png"},
	{[]byte{0x25, 0x50, 0x44, 0x46}, pdfType, ".pdf"},
}

func kindOf(content []byte) (string, string) {
	for _, kind := range kinds {
		if bytes.HasPrefix(content, kind.signature) {
			return kind.contentType, kind.extension
		}
	}
	return "", ""
}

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

// FileOf is the attachment attachmentID of projectID with its file, kept under folder, as seenAttachment finds it for held: changes.NotFound
// also for one whose file is not kept.
func FileOf(ctx context.Context, read *store.Queries, folder string, held access.Access, projectID, attachmentID uuid.UUID) (store.Attachment, []byte, error) {
	attachment, err := seenAttachment(ctx, read, held, projectID, attachmentID)
	return fileOf(folder, attachment, err)
}

// seenAttachment is the attachment attachmentID of projectID when held may read it, the one rule both doors read a file by: not found for one of
// another project (BR-33), nor for the file of an entry or a contract of a table held does not see (BR-31, #106 R9, findings row 496).
func seenAttachment(ctx context.Context, read *store.Queries, held access.Access, projectID, attachmentID uuid.UUID) (store.Attachment, error) {
	attachment, err := read.AttachmentOf(ctx, store.AttachmentOfParams{ID: attachmentID, ProjectID: projectID})
	if err != nil {
		return attachment, err
	}
	tables, err := read.TablesOfAttachment(ctx, attachmentID)
	if err == nil && slices.ContainsFunc(tables, func(table uuid.UUID) bool { return !held.Sees(projectID, table) }) {
		err = changes.NotFound
	}
	return attachment, err
}

// fileOf is attachment's file under folder, read once the lookup found it: changes.NotFound for none, or for a file not kept.
func fileOf(folder string, attachment store.Attachment, err error) (store.Attachment, []byte, error) {
	if _, err := changes.Found(attachment, err); err != nil {
		return attachment, nil, err
	}
	content, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(attachment.StoragePath)))
	if err != nil {
		return attachment, nil, changes.NotFound
	}
	return attachment, content, nil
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
		web.SendFile(w, r, attachment.ContentType, attachment.FileName, content)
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

// Sent is the file a form sent as "file", and its name; false once it has answered 400: fileRequired for a form that sent none, as the web's
// file forms say it (redix-api #107 R4), and a plain 400 for one that could not be read.
func Sent(w http.ResponseWriter, r *http.Request) ([]byte, string, bool) {
	content, name, err := FormFile(r)
	switch {
	case errors.Is(err, http.ErrMissingFile):
		problem.Refuse(w, r, http.StatusBadRequest, "fileRequired")
		return nil, "", false
	case err != nil:
		problem.Status(w, r, http.StatusBadRequest)
		return nil, "", false
	}
	return content, name, true
}

// FormFile is the file a form sent as "file", and its name; an error for none, or for one that could not be read.
func FormFile(r *http.Request) ([]byte, string, error) {
	file, header, err := r.FormFile("file")
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = file.Close() }()
	content, err := io.ReadAll(file)
	return content, header.Filename, err
}

// Upload is a file a form sent: what it holds and its name.
type Upload struct {
	Content []byte
	Name    string
}

// FormFiles is every file a form sent as "file", in order, as a form that sends several does - the web's contract form; an error for a form
// that is not multipart, or a file that could not be read.
func FormFiles(r *http.Request) ([]Upload, error) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		return nil, err
	}
	var files []Upload
	for _, header := range r.MultipartForm.File["file"] {
		file, err := header.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(file)
		_ = file.Close()
		if err != nil {
			return nil, err
		}
		files = append(files, Upload{Content: content, Name: header.Filename})
	}
	return files, nil
}

// Written is a file sent to be kept, already written under the attachments folder before the change that keeps it, so a file of many megabytes
// never holds the one writer while it is written (db.InTx, findings row 693). Whoever wrote it defers Forget, which removes it unless its change
// kept it.
type Written struct {
	attachment store.Attachment
	path       string
	sniffed    string
	kept       *bool
}

// Write writes content, sent as fileName, under folder as a file of projectID, its name trimmed to its last 255 letters: the file Keep keeps.
func Write(folder string, projectID uuid.UUID, content []byte, fileName string) (Written, error) {
	sniffed, extension := kindOf(content)
	name := filepath.Base(strings.ReplaceAll(strings.TrimSpace(fileName), "\\", "/"))
	if runes := []rune(name); len(runes) > fileNameMaxLength {
		name = string(runes[len(runes)-fileNameMaxLength:])
	}
	contentType := cmp.Or(sniffed, typeNamedBy(name))
	hash := sha256.Sum256(content)
	id := uuid.Must(uuid.NewV7())
	written := Written{attachment: store.Attachment{ID: id, ProjectID: projectID, StoragePath: projectID.String() + "/" + id.String() + extension, FileName: name,
		ContentType: contentType, SizeBytes: int64(len(content)), Sha256: hex.EncodeToString(hash[:])}, sniffed: sniffed, kept: new(bool)}
	written.path = filepath.Join(folder, filepath.FromSlash(written.attachment.StoragePath))
	if err := os.MkdirAll(filepath.Dir(written.path), 0o750); err != nil {
		return written, err
	}
	return written, os.WriteFile(written.path, content, 0o640)
}

// Forget removes the written file unless its change kept it: refused, not kept, or the same file sent again (findings row 341).
func (w Written) Forget() {
	if *w.kept {
		return
	}
	if err := os.Remove(w.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("the file of a change not kept stays on disk", "path", w.path, "error", err)
	}
}

// Keep keeps the written file for c's project, its row added with its line; the same file from the same person answers the one already kept,
// and false: the one way a file is kept, an entry's and a document's alike.
// An entry's must be a picture under the config's pictureLimitBytes or a PDF - invalidFileType, imageTooLarge - and with anyFile any file of at
// most its fileLimitBytes, fileTooLarge (#97 D2).
func (w Written) Keep(c changes.Change, anyFile bool) (store.Attachment, bool, error) {
	limits, err := config.FileLimitsOf(c.Ctx, c.Q)
	if err != nil {
		return store.Attachment{}, false, err
	}
	kept := w.attachment
	switch {
	case anyFile && kept.SizeBytes > limits.Any:
		return store.Attachment{}, false, changes.Refuse(http.StatusBadRequest, "fileTooLarge")
	case !anyFile && w.sniffed == "":
		return store.Attachment{}, false, changes.Refuse(http.StatusBadRequest, "invalidFileType")
	case !anyFile && w.sniffed != pdfType && kept.SizeBytes >= limits.Picture:
		return store.Attachment{}, false, changes.Refuse(http.StatusBadRequest, "imageTooLarge")
	}
	sent, err := c.Q.AttachmentSent(c.Ctx, store.AttachmentSentParams{ProjectID: c.ProjectID, UserID: c.Actor, Sha256: kept.Sha256})
	if err != nil || len(sent) > 0 {
		if len(sent) > 0 {
			return sent[0], false, err
		}
		return store.Attachment{}, false, err
	}
	kept.UploadedByUserID, kept.UploadedAt = c.Actor, c.Now
	*w.kept = true
	c.Undone(func() { *w.kept = false })
	if err := c.Q.AddAttachment(c.Ctx, store.AddAttachmentParams(kept)); err != nil {
		return kept, false, err
	}
	return kept, true, c.Record(history.Attach, "Attachments", kept.ID, nil, map[string]any{"ProjectId": kept.ProjectID, "StoragePath": kept.StoragePath,
		"FileName": kept.FileName, "ContentType": kept.ContentType, "SizeBytes": kept.SizeBytes, "Sha256": kept.Sha256,
		"UploadedByUserId": kept.UploadedByUserID, "UploadedAt": kept.UploadedAt})
}

// typesByExtension is what a document's file is by its extension: one table in the API, never the machine's own, so a file reads the same on the
// owner's PC and on the Ubuntu server, where .zip would read application/zip and .dwg image/vnd.dwg (redix-api #145).
var typesByExtension = map[string]string{
	".pdf":  "application/pdf",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".webp": "image/webp",
	".txt":  "text/plain",
	".csv":  "text/csv",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".xls":  "application/vnd.ms-excel",
	".xlsx": "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	".ppt":  "application/vnd.ms-powerpoint",
	".pptx": "application/vnd.openxmlformats-officedocument.presentationml.presentation",
	".zip":  "application/x-zip-compressed",
}

// typeNamedBy is what a file is by its extension, so the phone knows which app opens it; application/octet-stream for one the table does not
// name.
func typeNamedBy(name string) string {
	if byExtension, named := typesByExtension[strings.ToLower(filepath.Ext(name))]; named {
		return byExtension
	}
	return "application/octet-stream"
}
