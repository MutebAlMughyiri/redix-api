// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// filtersTrigger is when a filter bar draws its list again: once the «تصفية» panel closes, whatever was chosen in it, so a tick never draws the
// page again under the open panel (redix-api #183 R6, the owner, 24 Nov 2026); the search as it is typed; Enter.
const filtersTrigger = "toggle[newState=='closed'] from:.filter-panel, input changed delay:400ms from:[name='text'], submit"

// on says whether f narrows the list.
func (f filter) on(p page) bool { return f.summary(p) != "" }

// active is how many of on narrow a list, which its «تصفية» button says.
func active(on ...bool) int {
	count := 0
	for _, one := range on {
		if one {
			count++
		}
	}
	return count
}

// filter is one filter of a list's «تصفية» panel (redix-api #183, the owner, 24 Nov 2026): its word and what is chosen, opening its choices as
// one list. A one-choice filter's first choice is everything, which narrows nothing. Every choice keeps the element id it always had (R7).
type filter struct {
	id, label string
	choices   []filterChoice
	several   bool
}

// filterChoice is one choice of a filter: its element id, the field and value it sends, its word, and whether it is chosen.
type filterChoice struct {
	id, name, value, word string
	chosen                bool
}

// summary is what the button says is chosen beside its word, as the approved design says it: nothing while the filter narrows nothing; one or
// two choices by their words; more by how many.
func (f filter) summary(p page) string {
	var chosen []string
	for i, choice := range f.choices {
		if choice.chosen && (f.several || i > 0) {
			chosen = append(chosen, choice.word)
		}
	}
	if len(chosen) > 2 {
		return p.words.Of(translations.FiltersChosenCount, strconv.Itoa(len(chosen)))
	}
	return parts(chosen...)
}

// inputType is a choice's input: a checkbox among several, a radio button for one.
func (f filter) inputType() string {
	if f.several {
		return "checkbox"
	}
	return "radio"
}

// anchored is the CSS joining a filter's list to its button, under the button's id: a dot is no part of a CSS name.
func anchored(property, id string) string {
	return property + ": --" + strings.ReplaceAll(id, ".", "-")
}

// periodSummary is what the period's button says is chosen: from and to, either alone, or nothing.
func periodSummary(p page, from, to string) string {
	switch {
	case from != "" && to != "":
		return p.words.Of(translations.HistoryFromTo, typedDateText(from), typedDateText(to))
	case from != "":
		return p.words.Of(translations.FiltersSince, typedDateText(from))
	case to != "":
		return p.words.Of(translations.FiltersUntil, typedDateText(to))
	}
	return ""
}
