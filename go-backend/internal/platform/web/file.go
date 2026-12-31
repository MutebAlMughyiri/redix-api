// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
)

// SendFile answers content of contentType as a file to keep, named name: the plain filename with what is not ASCII as underscores, and the
// name itself as UTF-8 (RFC 6266), the one way the API hands a file it makes.
func SendFile(w http.ResponseWriter, contentType, name string, content []byte) {
	sendFile(w, "attachment", contentType, name, content)
}

// ShowFile answers content as SendFile does, for the browser to show where a page puts it - a picture, a PDF in its own viewer - rather than
// keep; a link with a download attribute still keeps it. The browser takes contentType as said, as it takes every answer's (Guarded).
func ShowFile(w http.ResponseWriter, contentType, name string, content []byte) {
	sendFile(w, "inline", contentType, name, content)
}

// Served answers content as contentType: a page or a document the API serves from its own files.
func Served(contentType string, content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(content)
	}
}

// Keep begins an answer of contentType named name for the browser to keep, as SendFile does, its content written after it: a file streamed as
// it is read, as the VAT statement's ZIP (redix-app #113).
func Keep(w http.ResponseWriter, contentType, name string) {
	begin(w, "attachment", contentType, name)
	w.WriteHeader(http.StatusOK)
}

// sendFile answers content of contentType named name, to keep or to show as disposition says.
func sendFile(w http.ResponseWriter, disposition, contentType, name string, content []byte) {
	begin(w, disposition, contentType, name)
	_, _ = w.Write(content)
}

// begin sets the headers of a file of contentType named name, to keep or to show as disposition says. A project's file is never kept by the
// browser's cache, so nothing of it stays there after signing out (findings row 698).
func begin(w http.ResponseWriter, disposition, contentType, name string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", disposition+"; filename="+asciiName(name)+"; filename*=UTF-8''"+url.PathEscape(name))
}

// asciiName is a file's name as the plain filename of a Content-Disposition carries it: what is not ASCII as underscores.
func asciiName(name string) string {
	return strings.Map(func(letter rune) rune {
		if letter > 0x7E || letter < 0x20 {
			return '_'
		}
		return letter
	}, name)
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
