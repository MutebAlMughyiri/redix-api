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
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/environment"
	"github.com/google/uuid"
)

// Stored is every setting the database keeps, by key, for the server to read as it starts (#186 R1).
func Stored(ctx context.Context, database db.DB) (map[string]string, error) {
	return storedIn(ctx, database.Queries())
}

// storedIn is every setting q's database keeps, by key.
func storedIn(ctx context.Context, q *store.Queries) (map[string]string, error) {
	rows, err := q.Values(ctx)
	if err != nil {
		return nil, err
	}
	stored := make(map[string]string, len(rows))
	for _, row := range rows {
		stored[row.Key] = row.Value
	}
	return stored, nil
}

// Save keeps values, each by its key, together: a new setting hidden, a kept one public or hidden as it was (#186 R4, R6); none of them when
// the settings they leave require an app build while a store's link is empty (environment.UpdateLinked, redix-app #139 R4).
func Save(ctx context.Context, database db.DB, values map[string]string) error {
	return database.InTx(ctx, func(q *store.Queries) error {
		for key, value := range values {
			if err := q.SaveValue(ctx, store.SaveValueParams{ID: uuid.Must(uuid.NewV7()), Key: key, Value: value}); err != nil {
				return err
			}
		}
		stored, err := storedIn(ctx, q)
		if err != nil {
			return err
		}
		return environment.UpdateLinked(stored)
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

// The key of the most rows one read of a list may ask (the owner, 11 Dec 2026, redix-api #212 R6; 30 Dec 2026, #235 R4).
const pageMost = "pageMost"

// PageMostOf is the most rows one read of a list may ask, the database's pageMost, read once as the server starts, as RequestSize is, so no page
// reads it again and a change holds from the instance's next start (redix-api #212 D3); a value missing or that is no whole number above 0 stops
// the server there, naming its key.
func PageMostOf(ctx context.Context, database db.DB) (int, error) {
	rows, err := database.Queries().Values(ctx)
	if err != nil {
		return 0, err
	}
	most, err := wholeOf(rows, pageMost)
	return int(most), err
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
