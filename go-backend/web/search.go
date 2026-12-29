// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"net/url"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/spelling"
)

// notFilters are the query keys that name what a tab shows, or how much of it, never what narrows its list (#180).
var notFilters = []string{"search", "opened", "before", "asking", "item", "contract", "table", "user", "entry"}

// searchOpen says whether a tab's search shows: asked for, its redraws carrying search=on so typing never folds it, or carrying a filter, so no
// filter narrows a list out of sight (the owner, 23 Nov 2026, #180 R1, R4, R6).
func searchOpen(query url.Values) bool {
	if query.Get("search") == "on" {
		return true
	}
	for key, values := range query {
		if !slices.Contains(notFilters, key) && slices.ContainsFunc(values, func(value string) bool { return value != "" }) {
			return true
		}
	}
	return false
}

// searchAddress is where a page's search toggle at path goes: while closed, to the page with its search asked for, its field taking the cursor;
// while open, to the page alone, the search closed and its filters cleared (#180 R2, R5).
func searchAddress(path string, open bool) string {
	if open {
		return path
	}
	if strings.Contains(path, "?") {
		return path + "&search=on&opened=1"
	}
	return path + "?search=on&opened=1"
}

// searchHolds says whether a list's search keeps a row: nothing typed keeps every row, and otherwise its fields hold text whichever way an Arabic
// word is spelled, in any case and in either digits - as the app's ListSearch keeps it (FR-43, spelling.Holds). Every list the web searches in the
// page asks it.
func searchHolds(text string, fields ...string) bool {
	return spelling.Holds(westernDigits(text), 0, westernDigits(strings.Join(fields, " ")))
}

// searchGroup is what a list's search keeps of a group's members, and whether the group shows, as the app's ListSearch.groupOf: every member
// when the group's own name holds the text, otherwise the members that hold it, a group keeping none hidden; nothing typed keeps everything.
func searchGroup[T any](text, name string, members []T, textOf func(T) string) ([]T, bool) {
	if searchHolds(text, name) {
		return members, true
	}
	kept := slices.DeleteFunc(slices.Clone(members), func(member T) bool { return !searchHolds(text, textOf(member)) })
	return kept, len(kept) > 0
}
