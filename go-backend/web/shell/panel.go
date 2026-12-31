// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"slices"

	"github.com/google/uuid"
)

// Found is the record of list whose id, as idOf reads it, is id, and whether list holds one: the record a details panel or a decision is about.
func Found[T any](list []T, id uuid.UUID, idOf func(T) uuid.UUID) (T, bool) {
	at := slices.IndexFunc(list, func(record T) bool { return idOf(record) == id })
	if at < 0 {
		var none T
		return none, false
	}
	return list[at], true
}

// FormTitle is a details form's title: the word of what adds a record while adding, the word of what edits it otherwise.
func FormTitle(p Page, adding bool, adds, edits string) string {
	if adding {
		return p.Words.Of(adds)
	}
	return p.Words.Of(edits)
}

// Said is what the details panel says beside an entry: what an action just did, why it could not, or what an action asks first - "remove" its
// question, "reject" its reason.
type Said struct {
	Notice, Refusal, Asking string
	// values fill the notice's or the refusal's places, such as the name of the set it is over.
	Values []string
	// Undo offers «تراجع» for an approved entry just removed softly, as the app's bar does (findings row 608).
	Undo bool
}
