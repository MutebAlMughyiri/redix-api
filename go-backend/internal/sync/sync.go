// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package sync answers what a phone keeps so it can work without a network (UC-030, FR-16): every list a person may see and needs to enter an
// entry, by the address the app reads it at, so a kept copy answers that same read (redix-api #140).
package sync

import (
	"bytes"
	"cmp"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
)

// syncView is what GET /projects/{projectId}/sync answers (UC-030).
type syncView struct {
	Stamp string                     `json:"stamp"`
	Lists map[string]json.RawMessage `json:"lists"`
}

// paged are the sync's lists their routes answer a page at a time, which it reads page after page, so it holds them whole (redix-api #235 D1).
var paged = map[string]bool{"/suppliers": true, "/contracts": true}

// listAt is what routes answers the caller at project's address, and its status: a list its route answers a page at a time read page after
// page (whole), any other in one read, each read once (findings row 786).
func listAt(routes http.Handler, r *http.Request, project, address string, most int) (json.RawMessage, int) {
	if paged[address] {
		return whole(routes, r, project+address, most)
	}
	return read(routes, r, project+address)
}

// whole is every row routes answers the caller at address, a list read a page at a time: page after page of most rows, each after the
// last row of the one before, until one comes back short (redix-api #235 D1); the status of the first that is not 200.
func whole(routes http.Handler, r *http.Request, address string, most int) (json.RawMessage, int) {
	var rows []json.RawMessage
	before := ""
	for {
		answer, status := read(routes, r, address+"?take="+strconv.Itoa(most)+"&before="+before)
		var page []json.RawMessage
		if status != http.StatusOK || json.Unmarshal(answer, &page) != nil {
			return nil, cmp.Or(status, http.StatusInternalServerError)
		}
		rows = append(rows, page...)
		var last struct {
			ID string `json:"id"`
		}
		if len(page) < most || json.Unmarshal(page[len(page)-1], &last) != nil {
			break
		}
		before = last.ID
	}
	written, _ := encode.JSON(rows)
	return written, http.StatusOK
}

// read is what routes answers the caller at address, with the caller's own headers but Accept-Encoding, and its status: the sync holds each
// list as JSON, and its own answer is gzipped once (redix-api #232).
func read(routes http.Handler, r *http.Request, address string) (json.RawMessage, int) {
	ask, err := http.NewRequestWithContext(r.Context(), http.MethodGet, address, nil)
	if err != nil {
		return nil, http.StatusInternalServerError
	}
	ask.Header = r.Header.Clone()
	ask.Header.Del("Accept-Encoding")
	answer := &recorded{header: http.Header{}, status: http.StatusOK}
	routes.ServeHTTP(answer, ask)
	return answer.body.Bytes(), answer.status
}

// recorded keeps what a route answered.
type recorded struct {
	header http.Header
	status int
	body   bytes.Buffer
}

// Header is the recorded answer's header.
func (a *recorded) Header() http.Header { return a.header }

// Write keeps the answer's body.
func (a *recorded) Write(b []byte) (int, error) { return a.body.Write(b) }

// WriteHeader keeps the answer's status.
func (a *recorded) WriteHeader(status int) { a.status = status }
