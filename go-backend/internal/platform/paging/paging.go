// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package paging owns how a list is read a page at a time: how many rows a page holds, the page after the row before names, and the answer
// once the list changed under it, for every list that grows, in the app and on the web (the owner, 30 Dec 2026, redix-api #235).
package paging

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Paging is how a person's lists are read a page at a time: Size rows when none is asked, their own number of rows, and the most a read of a
// list may ask, Most (redix-api #212, #235 R9).
type Paging struct{ Size, Most int }

// TakeOf is how many rows a read of a list takes for query: its take when that is a whole number above 0, Size when not, and Most at most,
// so no read answers a whole list at once (redix-api #212 R2, R6; #235 R4, R10).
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
func PageOf[T Keyed](p Paging, rows []T, query url.Values) (page []T, kept bool) {
	start := 0
	if before := query.Get("before"); before != "" {
		at := slices.IndexFunc(rows, func(row T) bool { return row.Key() == before })
		if at < 0 {
			return nil, false
		}
		start = at + 1
	}
	return rows[start:min(len(rows), start+p.TakeOf(query))], true
}

// Answer answers the page of rows r's query asks, as PageOf makes it: listChanged (409) when its before names a row rows no longer holds
// (redix-api #235 D6), and 500 when reading them failed, err. The page takes rows' place, so the API's document names each route's rows by
// their type (cmd/openapi).
func Answer[T Keyed](w http.ResponseWriter, r *http.Request, p Paging, rows []T, err error) {
	if err != nil {
		problem.Unexpected(w, r, err)
		return
	}
	rows, kept := PageOf(p, rows, r.URL.Query())
	if !kept {
		problem.Refuse(w, r, http.StatusConflict, "listChanged")
		return
	}
	web.JSON(w, r, http.StatusOK, rows)
}
