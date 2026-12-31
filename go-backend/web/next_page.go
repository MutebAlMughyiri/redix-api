// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"maps"
	"net/http"
	"net/url"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/paging"
)

// nextPages are the lists the web draws a page at a time, by their tab's name (redix-api #235 R5, D3): each draws the page after the row the
// request's before names, with the tab's search and filter, as the rows it adds under those shown and the mark that asks the next. A before
// that names no row of the list any more is errListChanged.
var nextPages = map[string]tab{"suppliers": site.suppliersNext, "documents": site.documentsNext, "contracts": site.contractsNext, "approvals": site.approvalsNext, "notifications": site.notificationsNext, "reports": site.reportsNext, "joinRequests": site.joinRequestsNext, "requests": site.requestsNext, "registered": site.registeredNext, "entries": site.entriesNext}

// errListChanged is a next page asked after a row its list no longer holds (redix-api #235 D6): the tab is drawn again from its first page.
var errListChanged = errors.New("the list changed under the page asked")

// nextPage is the page a list's mark asks as it scrolls into view (redix-api #235 R5), added under the rows shown; once the list changed under
// it (D6), the tab again from its first page, in place of the tab's content. 404 for a list not drawn a page at a time, and outside a project
// for a project's list; 403 for whoever may not open its tab.
func (s site) nextPage(w http.ResponseWriter, r *http.Request, p page) {
	name := r.PathValue("name")
	next, paged := nextPages[name]
	switch {
	case !paged, !p.inProject() && !slices.Contains(projectFree, name):
		http.NotFound(w, r)
		return
	case p.tabRefusal(name) != "":
		s.forbidden(w, r, p, tabNeeds[name][0])
		return
	}
	drawn, err := next(s, r, p)
	if errors.Is(err, errListChanged) {
		query := r.URL.Query()
		query.Del("before")
		r.URL.RawQuery = query.Encode()
		p.searching = searchOpen(query)
		w.Header().Set("HX-Retarget", "[id='web.content']")
		w.Header().Set("HX-Reswap", "innerHTML")
		drawn, err = contents[name](s, r, p)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	draw(w, r, http.StatusOK, drawn)
}

// nextMark is the mark under a list drawn a page at a time: the list it belongs to, by its tab's name, the id its rows are added under, and the
// address of the page after the one drawn, "" once that page came short and no other follows.
type nextMark struct {
	list, rows, address string
}

// pageIn is the page query asks of rows, as the API answers it (config.PageOf), and the mark that asks the next, with the same search and
// filter; errListChanged for a before rows no longer holds (redix-api #235 D6).
func pageIn[T paging.Keyed](reading paging.Paging, rows []T, list string, query url.Values) ([]T, nextMark, error) {
	page, kept := paging.PageOf(reading, rows, query)
	if !kept {
		return nil, nextMark{}, errListChanged
	}
	return page, markAfter(reading, page, list, query), nil
}

// markAfter is the mark under page, the page of list query asked: the address of the next, after page's last row with the same search and
// filter, while page came full.
func markAfter[T paging.Keyed](reading paging.Paging, page []T, list string, query url.Values) nextMark {
	next := nextMark{list: list, rows: list + ".rows"}
	if len(page) == reading.TakeOf(query) {
		after := maps.Clone(query)
		if after == nil {
			after = url.Values{}
		}
		after.Set("before", page[len(page)-1].Key())
		next.address = "/next/" + list + "?" + after.Encode()
	}
	return next
}
