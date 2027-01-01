// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package translations serves the words the app shows, one language at a time (UC-001); its wordkey package names each word by a constant.
package translations

//go:generate go run ../../cmd/wordkeys

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
)

// Fill is word with each {n} in it filled with fill[n], as the app fills a word: «بانتظار اعتمادك: {0}». The one filler an email and the web
// pages share.
func Fill(word string, fill ...string) string {
	for n, value := range fill {
		word = strings.ReplaceAll(word, "{"+strconv.Itoa(n)+"}", value)
	}
	return word
}

// Book is every language's words, read once as the server starts and never changed after, since words change only by a migration, which
// restarts the server (findings row 380): the one keeper of the words, which the app's bundle, the web's pages, the reports, the project
// files, the notices and the Telegram replies all read from memory, each in its own language (the owner, 31 Dec 2026, findings row 763).
type Book struct {
	byLanguage map[string]language
}

// language is one language's words by key, and the bundle the app reads them in with its ETag, made once.
type language struct {
	words  map[string]string
	bundle []byte
	etag   string
}

// Read is the Book of every word read reads, each size a word names - {pictureMegabytes}, {fileMegabytes} - filled with the config's file
// limits, so a message says the limit that holds (the owner, 24 Nov 2026, redix-api #97 D2). The error is the database's or the config's.
func Read(ctx context.Context, read *store.Queries) (Book, error) {
	rows, err := read.Words(ctx)
	if err != nil {
		return Book{}, err
	}
	limits, err := config.FileLimitsOf(ctx, read)
	if err != nil {
		return Book{}, err
	}
	sizes := strings.NewReplacer("{pictureMegabytes}", config.Megabytes(limits.Picture), "{fileMegabytes}", config.Megabytes(limits.Any))
	byLanguage := map[string]map[string]string{}
	for _, row := range rows {
		if byLanguage[row.Language] == nil {
			byLanguage[row.Language] = map[string]string{}
		}
		byLanguage[row.Language][row.Key] = sizes.Replace(row.Value)
	}
	book := Book{byLanguage: make(map[string]language, len(byLanguage))}
	for name, words := range byLanguage {
		bundle, err := encode.JSON(words)
		if err != nil {
			return Book{}, err
		}
		sum := sha256.Sum256(bundle)
		book.byLanguage[name] = language{words: words, bundle: bundle, etag: `"` + strings.ToUpper(hex.EncodeToString(sum[:])) + `"`}
	}
	return book, nil
}

// In is every word of language by its key, empty for a language with none. The map is the Book's own, read by many at once: never written.
func (b Book) In(language string) map[string]string {
	return b.byLanguage[language].words
}
