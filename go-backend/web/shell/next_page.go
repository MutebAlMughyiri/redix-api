// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
)

// ErrListChanged is a next page asked after a row its list no longer holds (redix-api #235 D6): the tab is drawn again from its first page.
var ErrListChanged = errors.New("the list changed under the page asked")

// nextPage is the page a list's mark asks as it scrolls into view (redix-api #235 R5), added under the rows shown; once the list changed under
// it (D6), the tab again from its first page, in place of the tab's content. 404 for a list not drawn a page at a time, and outside a project
// for a project's list; 403 for whoever may not open its tab.
func (s Site) nextPage(w http.ResponseWriter, r *http.Request, p Page) {
	name := r.PathValue("name")
	next, paged := s.Nexts[name]
	switch {
	case !paged, !p.InProject() && !slices.Contains(projectFree, name):
		http.NotFound(w, r)
		return
	case p.TabRefusal(name) != "":
		s.Forbidden(w, r, p, tabNeeds[name][0])
		return
	}
	drawn, err := next(r, p)
	if errors.Is(err, ErrListChanged) {
		query := r.URL.Query()
		query.Del("before")
		r.URL.RawQuery = query.Encode()
		p.Searching = searchOpen(query)
		w.Header().Set("HX-Retarget", "[id='web.content']")
		w.Header().Set("HX-Reswap", "innerHTML")
		drawn, err = s.Contents[name](r, p)
	}
	if err != nil {
		Failed(w, r, err)
		return
	}
	Draw(w, r, http.StatusOK, drawn)
}

// NextMark is the mark under a list drawn a page at a time: the list it belongs to, by its tab's name, the id its rows are added under, and the
// address of the page after the one drawn, "" once that page came short and no other follows.
type NextMark struct {
	List, Rows, Address string
}

// PageIn is the page query asks of rows, as the API answers it (config.PageOf), and the mark that asks the next, with the same search and
// filter; ErrListChanged for a before rows no longer holds (redix-api #235 D6).
func PageIn[T paging.Keyed](reading paging.Paging, rows []T, list string, query url.Values) ([]T, NextMark, error) {
	page, kept := paging.PageOf(reading, rows, query)
	if !kept {
		return nil, NextMark{}, ErrListChanged
	}
	return page, MarkAfter(reading, page, list, query), nil
}

// MarkAfter is the mark under page, the page of list query asked: the address of the next, after page's last row with the same search and
// filter, while page came full.
func MarkAfter[T paging.Keyed](reading paging.Paging, page []T, list string, query url.Values) NextMark {
	next := NextMark{List: list, Rows: list + ".rows"}
	if len(page) == reading.TakeOf(query) {
		after := maps.Clone(query)
		if after == nil {
			after = url.Values{}
		}
		after.Set("before", page[len(page)-1].Key())
		next.Address = "/next/" + list + "?" + after.Encode()
	}
	return next
}
