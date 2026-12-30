// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package sync answers what a phone keeps so it can work without a network (UC-030, FR-16): every list a person may see and needs to enter an
// entry, by the address the app reads it at, so a kept copy answers that same read (redix-api #140).
package sync

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/config"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/encode"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// syncView is what GET /projects/{projectId}/sync answers (UC-030).
type syncView struct {
	Stamp string                     `json:"stamp"`
	Lists map[string]json.RawMessage `json:"lists"`
}

// Map routes the sync, for whoever reads the project (UC-030). Each list is read through routes itself, as the app reads it, so every list has the
// one owner its own route is, and one the person may not read is left out (redix-api #208 D18).
func Map(router *web.Router, gate *access.Gate, paging config.Paging) {
	// Answers a stamp, and every list changed since the stamp sent, each under the path it is read at.
	router.Handle("GET", "/projects/{projectId:guid}/sync", gate.Needs(access.ReadProject, func(w http.ResponseWriter, r *http.Request, _ access.Caller) {
		project := "/projects/" + web.ID(r, "projectId").String()
		lists := map[string]json.RawMessage{}
		for _, address := range []string{"/categories/offered?side=expenses", "/entry-tables", "/columns", "/suppliers", "/suppliers/search?text=",
			"/contracts", "/contracts/standing", "/accounts", "/accounts/offered", "/accounts/offered/revenue", "/payment-methods", "/payment-methods/offered"} {
			answer, status := read(router, r, project+address)
			if paged[address] {
				answer, status = whole(router, r, project+address, paging)
			}
			if status == http.StatusForbidden {
				continue
			}
			if status != http.StatusOK {
				problem.Unexpected(w, r, fmt.Errorf("%s answered %d", address, status))
				return
			}
			lists[project+address] = answer
		}
		written, _ := encode.JSON(lists)
		hash := sha256.Sum256(written)
		stamp := hex.EncodeToString(hash[:])
		if r.URL.Query().Get("since") == stamp {
			lists = map[string]json.RawMessage{}
		}
		web.JSON(w, r, http.StatusOK, syncView{stamp, lists})
	}))
}

// paged are the sync's lists their routes answer a page at a time, which it reads page after page, so it holds them whole (redix-api #235 D1).
var paged = map[string]bool{"/suppliers": true, "/contracts": true}

// whole is every row routes answers the caller at address, a list read a page at a time: page after page of paging.Most rows, each after the
// last row of the one before, until one comes back short (redix-api #235 D1); the status of the first that is not 200.
func whole(routes http.Handler, r *http.Request, address string, paging config.Paging) (json.RawMessage, int) {
	var rows []json.RawMessage
	before := ""
	for {
		answer, status := read(routes, r, address+"?take="+strconv.Itoa(paging.Most)+"&before="+before)
		var page []json.RawMessage
		if status != http.StatusOK || json.Unmarshal(answer, &page) != nil {
			return nil, cmp.Or(status, http.StatusInternalServerError)
		}
		rows = append(rows, page...)
		var last struct {
			ID string `json:"id"`
		}
		if len(page) < paging.Most || json.Unmarshal(page[len(page)-1], &last) != nil {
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
