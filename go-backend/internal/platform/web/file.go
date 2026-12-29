// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/gzipped"
)

// SendFile answers content of contentType as a file to keep, named name: the plain filename with what is not ASCII as underscores, and the
// name itself as UTF-8 (RFC 6266), the one way the API hands a file it makes; a JSON file gzipped for a client that takes it (gzipped.Write).
func SendFile(w http.ResponseWriter, r *http.Request, contentType, name string, content []byte) {
	sendFile(w, r, "attachment", contentType, name, content)
}

// ShowFile answers content as SendFile does, for the browser to show where a page puts it - a picture, a PDF in its own viewer - rather than
// keep; a link with a download attribute still keeps it. The browser takes contentType as said, as it takes every answer's (Guarded).
func ShowFile(w http.ResponseWriter, r *http.Request, contentType, name string, content []byte) {
	sendFile(w, r, "inline", contentType, name, content)
}

// Served answers content as contentType, JSON gzipped for a client that takes it: a page or a document the API serves from its own files.
func Served(contentType string, content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		gzipped.Write(w, r, http.StatusOK, content)
	}
}

// Keep begins an answer of contentType named name for the browser to keep, as SendFile does, its content written after it: a file streamed as
// it is read, as the VAT statement's ZIP (redix-app #113).
func Keep(w http.ResponseWriter, contentType, name string) {
	begin(w, "attachment", contentType, name)
	w.WriteHeader(http.StatusOK)
}

// sendFile answers content of contentType named name, to keep or to show as disposition says.
func sendFile(w http.ResponseWriter, r *http.Request, disposition, contentType, name string, content []byte) {
	begin(w, disposition, contentType, name)
	gzipped.Write(w, r, http.StatusOK, content)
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
