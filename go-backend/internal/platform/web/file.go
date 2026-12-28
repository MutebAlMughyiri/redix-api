// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/http"
	"net/url"
	"strings"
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

// Served answers content, kept as it is, as contentType: a page the API serves from its own files.
func Served(contentType string, content []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		_, _ = w.Write(content)
	}
}

// Keep begins an answer of contentType named name for the browser to keep, as SendFile does, its content written after it: a file streamed as
// it is read, as the VAT statement's ZIP (redix-app #113).
func Keep(w http.ResponseWriter, contentType, name string) { begin(w, "attachment", contentType, name) }

// sendFile answers content of contentType named name, to keep or to show as disposition says.
func sendFile(w http.ResponseWriter, disposition, contentType, name string, content []byte) {
	begin(w, disposition, contentType, name)
	_, _ = w.Write(content)
}

// begin answers 200 with the headers of a file of contentType named name, to keep or to show as disposition says. A project's file is never kept
// by the browser's cache, so nothing of it stays there after signing out (findings row 698).
func begin(w http.ResponseWriter, disposition, contentType, name string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", disposition+"; filename="+asciiName(name)+"; filename*=UTF-8''"+url.PathEscape(name))
	w.WriteHeader(http.StatusOK)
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
