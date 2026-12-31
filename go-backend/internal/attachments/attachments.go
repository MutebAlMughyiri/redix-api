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
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/history"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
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

// FileOf is the attachment attachmentID of projectID with its file, kept under folder, as Seen finds it for held: changes.NotFound
// also for one whose file is not kept.
func FileOf(ctx context.Context, read *store.Queries, folder string, held access.Access, projectID, attachmentID uuid.UUID) (store.Attachment, []byte, error) {
	attachment, err := Seen(ctx, read, held, projectID, attachmentID)
	return fileOf(folder, attachment, err)
}

// Seen is the attachment attachmentID of projectID when held may read it, as SeenAmong decides it: changes.NotFound, with no attachment, for
// one it leaves out (BR-31, BR-33, #106 R9, findings rows 496, 747).
func Seen(ctx context.Context, read *store.Queries, held access.Access, projectID, attachmentID uuid.UUID) (store.Attachment, error) {
	seen, err := SeenAmong(ctx, read, held, projectID, []uuid.UUID{attachmentID})
	if err != nil {
		return store.Attachment{}, err
	}
	if len(seen) == 0 {
		return store.Attachment{}, changes.NotFound
	}
	return seen[0], nil
}

// SeenAmong are the attachments of projectID among ids that held may read, in ids' order, the one rule both doors read a file or its name by:
// one of another project or of none is left out (BR-33), and so is the file of an entry or a contract of a table held does not see (BR-31,
// findings row 496). Two reads whatever the number of ids, none for no id (findings row 761); the error is the database's.
func SeenAmong(ctx context.Context, read *store.Queries, held access.Access, projectID uuid.UUID, ids []uuid.UUID) ([]store.Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	found, err := read.AttachmentsAmong(ctx, store.AttachmentsAmongParams{ProjectID: projectID, Ids: ids})
	if err != nil {
		return nil, err
	}
	tables, err := read.TablesOfAttachments(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := map[uuid.UUID]store.Attachment{}
	for _, attachment := range found {
		byID[attachment.ID] = attachment
	}
	for _, table := range tables {
		if !held.Sees(projectID, table.TableID) {
			delete(byID, table.AttachmentID)
		}
	}
	var seen []store.Attachment
	for _, id := range ids {
		if attachment, kept := byID[id]; kept {
			seen = append(seen, attachment)
		}
	}
	return seen, nil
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
