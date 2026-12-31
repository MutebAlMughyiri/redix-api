// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// FiltersTrigger is when a filter bar draws its list again: once the «تصفية» panel closes, whatever was chosen in it, so a tick never draws the
// page again under the open panel (redix-api #183 R6, the owner, 24 Nov 2026); the search as it is typed; Enter.
const FiltersTrigger = "toggle[newState=='closed'] from:.filter-panel, input changed delay:400ms from:[name='text'], submit"

// On says whether f narrows the list.
func (f Filter) On(p Page) bool { return f.summary(p) != "" }

// Active is how many of on narrow a list, which its «تصفية» button says.
func Active(on ...bool) int {
	count := 0
	for _, one := range on {
		if one {
			count++
		}
	}
	return count
}

// Filter is one filter of a list's «تصفية» panel (redix-api #183, the owner, 24 Nov 2026): its word and what is chosen, opening its choices as
// one list. A one-choice filter's first choice is everything, which narrows nothing. Every choice keeps the element id it always had (R7).
type Filter struct {
	Id, Label string
	Choices   []FilterChoice
	Several   bool
}

// FilterChoice is one choice of a filter: its element id, the field and value it sends, its word, and whether it is chosen.
type FilterChoice struct {
	Id, Name, Value, Word string
	Chosen                bool
}

// summary is what the button says is chosen beside its word, as the approved design says it: nothing while the filter narrows nothing; one or
// two choices by their words; more by how many.
func (f Filter) summary(p Page) string {
	var chosen []string
	for i, choice := range f.Choices {
		if choice.Chosen && (f.Several || i > 0) {
			chosen = append(chosen, choice.Word)
		}
	}
	if len(chosen) > 2 {
		return p.Words.Of(translations.FiltersChosenCount, strconv.Itoa(len(chosen)))
	}
	return PartsLine(chosen...)
}

// inputType is a choice's input: a checkbox among several, a radio button for one.
func (f Filter) inputType() string {
	if f.Several {
		return "checkbox"
	}
	return "radio"
}

// anchored is the CSS joining a filter's list to its button, under the button's id: a dot is no part of a CSS name.
func anchored(property, id string) string {
	return property + ": --" + strings.ReplaceAll(id, ".", "-")
}

// PeriodSummary is what the period's button says is chosen: from and to, either alone, or nothing.
func PeriodSummary(p Page, from, to string) string {
	switch {
	case from != "" && to != "":
		return p.Words.Of(translations.HistoryFromTo, typedDateText(from), typedDateText(to))
	case from != "":
		return p.Words.Of(translations.FiltersSince, typedDateText(from))
	case to != "":
		return p.Words.Of(translations.FiltersUntil, typedDateText(to))
	}
	return ""
}
