// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package translations

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes GET /translations/{language}, open without sign-in because the sign-in screen needs its words (UC-001), from book, the one the
// web's pages read too.
func Map(router *web.Router, book Book) {
	// Every word of a language, ar or en, in one bundle with its ETag, open to anyone.
	router.Handle("GET", "/translations/{language}", book.bundle)
}

// bundle answers every word of the language r names as one JSON object keyed by word key, with its ETag, gzipped for a client that takes it;
// 304 while the bundle is unchanged, 404 for a language with no words.
func (b Book) bundle(w http.ResponseWriter, r *http.Request) {
	asked, kept := b.byLanguage[r.PathValue("language")]
	if !kept {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	w.Header().Set("ETag", asked.etag)
	if r.Header.Get("If-None-Match") == asked.etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(asked.bundle)
}
