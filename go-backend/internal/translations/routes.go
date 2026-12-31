// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package translations

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Map routes GET /translations/{language}, open without sign-in because the sign-in screen needs its words (UC-001), read through book, the
// one the web's pages read too.
func Map(router *web.Router, database db.DB, book *Book) {
	read := database.Queries()
	// Every word of a language, ar or en, in one bundle with its ETag, open to anyone.
	router.Handle("GET", "/translations/{language}", func(w http.ResponseWriter, r *http.Request) {
		bundle(w, r, read, book)
	})
}

// bundle answers every word of a language as one JSON object keyed by word key, with an ETag, gzipped for a client that takes it; 304 while
// the bundle is unchanged, 404 for a language with no words.
func bundle(w http.ResponseWriter, r *http.Request, read *store.Queries, book *Book) {
	byKey, err := book.Words(r.Context(), read, r.PathValue("language"))
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	if len(byKey) == 0 {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	body, _ := encode.JSON(byKey)
	sum := sha256.Sum256(body)
	etag := `"` + strings.ToUpper(hex.EncodeToString(sum[:])) + `"`
	w.Header().Set("ETag", etag)
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}
