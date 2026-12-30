// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package config owns config_values, every setting an instance needs (redix-api #186 R1): it serves the public ones, which the app reads at
// start before anyone signs in, such as how long it waits for an answer and the VAT rate (UC-070), and hands the server the rest, its keys
// among them, which no route answers (#186 R3).
package config

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Map routes GET /config, open to everyone (UC-070, #186 R3). Beside the configuration values it answers fixed, the limits the API's checks hold to
// that are no configuration value, each by its key, so the app checks a field against the API's own number before it sends (redix-api #107 R8), and
// lists, what the app shows as the API keeps it, each by its key with its members joined by commas (findings rows 645, 646).
func Map(router *web.Router, database db.DB, fixed map[string]int, lists map[string][]string) {
	values := database.Queries()
	// Every public setting and every fixed limit, by its key, open to anyone.
	router.Handle("GET", "/config", func(w http.ResponseWriter, r *http.Request) {
		rows, err := values.PublicValues(r.Context())
		if err != nil {
			problem.Unexpected(w, r, err)
			return
		}
		byKey := make(map[string]string, len(rows)+len(fixed))
		for _, row := range rows {
			byKey[row.Key] = row.Value
		}
		for key, limit := range fixed {
			byKey[key] = strconv.Itoa(limit)
		}
		for key, list := range lists {
			byKey[key] = strings.Join(list, ",")
		}
		web.JSON(w, r, http.StatusOK, byKey)
	})
}

// Stored is every setting the database keeps, by key, for the server to read as it starts (#186 R1).
func Stored(ctx context.Context, database db.DB) (map[string]string, error) {
	rows, err := database.Queries().Values(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]string, len(rows))
	for _, row := range rows {
		stored[row.Key] = row.Value
	}
	return stored, nil
}

// Save keeps values, each by its key, together: a new setting hidden, a kept one public or hidden as it was (#186 R4, R6).
func Save(ctx context.Context, database db.DB, values map[string]string) error {
	return database.InTx(ctx, func(q *store.Queries) error {
		for key, value := range values {
			if err := q.SaveValue(ctx, store.SaveValueParams{ID: uuid.Must(uuid.NewV7()), Key: key, Value: value}); err != nil {
				return err
			}
		}
		return nil
	})
}

// requestSize is the key of the largest request the API and the web read, in megabytes.
const requestSize = "requestSizeMegabytes"

// RequestSize is the largest request body, in bytes, the API and the web read: the value requestSizeMegabytes, 30 to start with, so the
// largest file a person may send, fileLimitBytes (fileTooLarge), fits with room for its form, and a larger body is refused before any route
// reads it (redix-api #145 R17; the owner, 23 Nov 2026: kept in this table). The server reads it as it starts, so a change holds from the
// instance's next start; a value that is no whole number of megabytes above 0, or none, stops it there, naming the key.
func RequestSize(ctx context.Context, database db.DB) (int64, error) {
	rows, err := database.Queries().Values(ctx)
	if err != nil {
		return 0, err
	}
	megabytes, err := wholeOf(rows, requestSize)
	return megabytes << 20, err
}

// The keys of the largest files a person may send (NFR-06; the owner, 24 Nov 2026, redix-api #97 D2): a picture an entry keeps is under
// pictureLimitBytes, any other file, a document's, at most fileLimitBytes.
const (
	pictureLimit = "pictureLimitBytes"
	fileLimit    = "fileLimitBytes"
)

// FileLimits is how large a file may be, in bytes: a picture an entry keeps under Picture, any other file Any at most (NFR-06, #97 D2).
type FileLimits struct{ Picture, Any int64 }

// FileLimitsOf is the file limits q's config values name, read each time they are asked, so a changed value holds at once; the error names a
// value missing or that is no whole number above 0, or is the database's.
func FileLimitsOf(ctx context.Context, q *store.Queries) (FileLimits, error) {
	rows, err := q.Values(ctx)
	if err != nil {
		return FileLimits{}, err
	}
	picture, pictureErr := wholeOf(rows, pictureLimit)
	file, fileErr := wholeOf(rows, fileLimit)
	return FileLimits{Picture: picture, Any: file}, errors.Join(pictureErr, fileErr)
}

// The keys of how many rows a page of a list holds when none is asked, and the most one read of a list may ask (the owner, 11 Dec 2026,
// redix-api #212 R5, R6; 30 Dec 2026, #235 R3, R4).
const (
	pageSize = "pageSize"
	pageMost = "pageMost"
)

// Paging is how many rows a page holds when none is asked, Size, and the most a read of a list may ask, Most (redix-api #212, #235).
type Paging struct{ Size, Most int }

// PagingOf is the paging the database's config values name, read once as the server starts, as RequestSize is, so no page reads it again and a
// change holds from the instance's next start (redix-api #212 D3), Size never past Most (#235 R4); a value missing or that is no whole number
// above 0 stops the server there, naming its key.
func PagingOf(ctx context.Context, database db.DB) (Paging, error) {
	rows, err := database.Queries().Values(ctx)
	if err != nil {
		return Paging{}, err
	}
	size, sizeErr := wholeOf(rows, pageSize)
	most, mostErr := wholeOf(rows, pageMost)
	return Paging{Size: int(min(size, most)), Most: int(most)}, errors.Join(sizeErr, mostErr)
}

// TakeOf is how many rows a read of a list takes for query: its take when that is a whole number above 0, Size when not, and Most at most,
// so no read answers a whole list at once (redix-api #212 R2, R6; #235 R4).
func (p Paging) TakeOf(query url.Values) int {
	take, err := strconv.Atoi(query.Get("take"))
	if err != nil || take <= 0 {
		take = p.Size
	}
	return min(take, p.Most)
}

// Keyed is a row of a paged list, which names itself by Key, its id or a report's number, as a next page's before names it (redix-api #235 R2).
type Keyed interface{ Key() string }

// PageOf is the page of rows, a list in its order, that query asks: as many as TakeOf says, after the row its before names, the first ones when
// it names none (the owner, 30 Dec 2026, redix-api #235 R1, R2). kept is false when before names a row rows no longer holds, decided, removed or
// left since the page before was read, so the list is read again from its first page and no row is skipped or shown twice (D6).
func PageOf[T Keyed](paging Paging, rows []T, query url.Values) (page []T, kept bool) {
	start := 0
	if before := query.Get("before"); before != "" {
		at := slices.IndexFunc(rows, func(row T) bool { return row.Key() == before })
		if at < 0 {
			return nil, false
		}
		start = at + 1
	}
	return rows[start:min(len(rows), start+paging.TakeOf(query))], true
}

// AnswerPage answers the page of rows r's query asks, as PageOf makes it: listChanged (409) when its before names a row rows no longer holds
// (redix-api #235 D6), and 500 when reading them failed, err. The page takes rows' place, so the API's document names each route's rows by
// their type (cmd/openapi).
func AnswerPage[T Keyed](w http.ResponseWriter, r *http.Request, paging Paging, rows []T, err error) {
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	rows, kept := PageOf(paging, rows, r.URL.Query())
	if !kept {
		problem.Refuse(w, r, http.StatusConflict, "listChanged")
		return
	}
	web.JSON(w, r, http.StatusOK, rows)
}

// Megabytes is a limit of bytes as the words say it, in megabytes of a million bytes: «25», or «2.5» for a part of one.
func Megabytes(bytes int64) string {
	return strconv.FormatFloat(float64(bytes)/1_000_000, 'f', -1, 64)
}

// wholeOf is the value key holds among rows, a whole number above 0; the error names key when none does.
func wholeOf(rows []store.ValuesRow, key string) (int64, error) {
	for _, row := range rows {
		if row.Key == key {
			number, err := strconv.ParseInt(row.Value, 10, 64)
			if err != nil || number <= 0 {
				return 0, fmt.Errorf("the config value %s is %q, not a whole number above 0", key, row.Value)
			}
			return number, nil
		}
	}
	return 0, fmt.Errorf("the config value %s is missing", key)
}
