// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

// formTitle is a details form's title: the word of what adds a record while adding, the word of what edits it otherwise.
func formTitle(p page, adding bool, adds, edits string) string {
	if adding {
		return p.words.Of(adds)
	}
	return p.words.Of(edits)
}
