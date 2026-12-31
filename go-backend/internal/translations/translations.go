// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package translations serves the words the app shows, one language at a time (UC-001).
package translations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Fill is word with each {n} in it filled with fill[n], as the app fills a word: «بانتظار اعتمادك: {0}». The one filler an email and the web
// pages share.
func Fill(word string, fill ...string) string {
	for n, value := range fill {
		word = strings.ReplaceAll(word, "{"+strconv.Itoa(n)+"}", value)
	}
	return word
}

// Map routes GET /translations/{language}, open without sign-in because the sign-in screen needs its words (UC-001), read through book, the
// one the web's pages read too.
func Map(router *web.Router, database db.DB, book *Book) {
	read := database.Queries()
	// Every word of a language, ar or en, in one bundle with its ETag, open to anyone.
	router.Handle("GET", "/translations/{language}", func(w http.ResponseWriter, r *http.Request) {
		bundle(w, r, read, book)
	})
}

// Words is every word of language by its key, a size a word names - {pictureMegabytes}, {fileMegabytes} - filled with the config's file limits,
// so a message always says the limit that holds (the owner, 24 Nov 2026, redix-api #97 D2): the one reader of the words, the app's bundle and
// the web's pages alike. Empty for a language with none; the error is the database's or the config's.
func Words(ctx context.Context, q *store.Queries, language string) (map[string]string, error) {
	rows, err := q.WordsIn(ctx, language)
	if err != nil {
		return nil, err
	}
	return sized(ctx, q, rows)
}

// sized is rows by their key, each size a word names filled with the file limits q's config names now. The error is the config's.
func sized(ctx context.Context, q *store.Queries, rows []store.WordsInRow) (map[string]string, error) {
	limits, err := config.FileLimitsOf(ctx, q)
	if err != nil {
		return nil, err
	}
	sizes := strings.NewReplacer("{pictureMegabytes}", config.Megabytes(limits.Picture), "{fileMegabytes}", config.Megabytes(limits.Any))
	byKey := make(map[string]string, len(rows))
	for _, row := range rows {
		byKey[row.Key] = sizes.Replace(row.Value)
	}
	return byKey, nil
}

// Book is each language's words as the database holds them, read the first time the language is asked and kept, since words change only by a
// migration, which restarts the server (findings row 380); each reading fills the sizes with the file limits that hold then, so a changed limit
// shows at once (redix-api #97 D2). The one keeper of the words, the app's bundle and the web's pages alike (redix-api #230). A failed read
// keeps nothing.
type Book struct {
	lock       sync.Mutex
	byLanguage map[string][]store.WordsInRow
}

// NewBook is a Book holding no language yet.
func NewBook() *Book { return &Book{byLanguage: map[string][]store.WordsInRow{}} }

// Words is every word of language as Words reads it, from the rows b keeps.
func (b *Book) Words(ctx context.Context, q *store.Queries, language string) (map[string]string, error) {
	rows, err := b.rowsOf(ctx, q, language)
	if err != nil {
		return nil, err
	}
	return sized(ctx, q, rows)
}

// rowsOf is language's words as the database holds them, read from q the first time.
func (b *Book) rowsOf(ctx context.Context, q *store.Queries, language string) ([]store.WordsInRow, error) {
	b.lock.Lock()
	defer b.lock.Unlock()
	if rows, kept := b.byLanguage[language]; kept {
		return rows, nil
	}
	rows, err := q.WordsIn(ctx, language)
	if err == nil {
		b.byLanguage[language] = rows
	}
	return rows, err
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
