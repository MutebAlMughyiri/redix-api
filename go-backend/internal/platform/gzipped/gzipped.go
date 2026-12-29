// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package gzipped owns when an answer goes gzipped: every JSON answer of the API, and every page and file of the web, for a client that
// takes it. An answer over about 14 KB took a round trip more for each doubling to reach a phone or a browser on dev (the owner, 29 and 30 Dec
// 2026, redix-api #232).
package gzipped

import (
	"compress/gzip"
	"io"
	"mime"
	"net/http"
	"strings"
)

// Takes is whether the client said it takes a gzipped answer.
func Takes(r *http.Request) bool { return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") }

// Write answers status with body, whose type is already set on w: JSON, an answer's or a refusal's, gzipped for a client that takes it; any
// other type goes as it is, the owner having chosen JSON (30 Dec 2026), and a workbook, a PDF, a ZIP and a picture being compressed already.
func Write(w http.ResponseWriter, r *http.Request, status int, body []byte) {
	answer, end := io.Writer(w), func() {}
	if isJSON(w.Header().Get("Content-Type")) {
		answer, end = Start(w, r)
	}
	w.WriteHeader(status)
	_, _ = answer.Write(body)
	end()
}

// Start begins an answer gzipped for a client that takes it, before its status is written: what to write the answer to, and what ends it, which
// is called before the handler returns so the answer is whole.
func Start(w http.ResponseWriter, r *http.Request) (io.Writer, func()) {
	w.Header().Set("Vary", "Accept-Encoding")
	if !Takes(r) {
		return w, func() {}
	}
	w.Header().Set("Content-Encoding", "gzip")
	zipped := gzip.NewWriter(w)
	return zipped, func() { _ = zipped.Close() }
}

// isJSON is whether contentType names JSON: an answer's, or a refusal's problem details.
func isJSON(contentType string) bool {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	return mediaType == "application/json" || mediaType == "application/problem+json"
}
