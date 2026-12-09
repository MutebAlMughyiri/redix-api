// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"slices"

	"github.com/google/uuid"
)

// found is the record of list whose id, as idOf reads it, is id, and whether list holds one: the record a details panel or a decision is about.
func found[T any](list []T, id uuid.UUID, idOf func(T) uuid.UUID) (T, bool) {
	at := slices.IndexFunc(list, func(record T) bool { return idOf(record) == id })
	if at < 0 {
		var none T
		return none, false
	}
	return list[at], true
}

// formTitle is a details form's title: the word of what adds a record while adding, the word of what edits it otherwise.
func formTitle(p page, adding bool, adds, edits string) string {
	if adding {
		return p.words.Of(adds)
	}
	return p.words.Of(edits)
}
