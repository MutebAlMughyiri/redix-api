// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
)

// What the setup pages share - Main categories, Items and Columns (UC-012, UC-013, redix-api #196 R1 to R6): the gate of their changes, and the one
// popup every form of theirs opens in, the details panel showing only the row clicked (R12).

// panelTarget is the details panel, and popupTarget the shell's popup, as htmx is told to draw in them.
const (
	panelTarget = "[id='web.details']"
	popupTarget = "[id='web.popup']"
)

// popupFollows opens the shell's popup once a form is drawn in it, and closes it once an answer leaves it empty: a form kept closes its popup
// (redix-api #196 R12). A constant of our own, holding no person's data.
const popupFollows = `if (event.detail.target !== this) return; if (!this.hasChildNodes()) { if (this.open) this.close() } else if (!this.open) this.showModal()`

// closePopup closes the popup it is pressed in, as Escape does: its ✕ and Cancel. A constant of our own, holding no person's data.
const closePopup = `this.closest('dialog').close()`

// shaper is r's page for whoever shapes the project open in it, ok false once the answer says why not: 404 with no project open or a form that
// cannot be read, and without ManageStructure 404 to a page asked for and 403 to a change.
func (s site) shaper(w http.ResponseWriter, r *http.Request) (p page, ok bool) {
	if p, ok = s.working(w, r); !ok {
		return p, false
	}
	may := p.may(access.ManageStructure)
	if !p.inProject() || r.ParseForm() != nil || (!may && r.Method == http.MethodGet) {
		http.NotFound(w, r)
		return p, false
	}
	if !may {
		http.Error(w, http.StatusText(http.StatusForbidden), http.StatusForbidden)
	}
	return p, may
}

// mayShape says whether p's caller may change the project's structure: ManageStructure, in a project not finished, as the app's
// mayChangeStructure (AC-04.1).
func (p page) mayShape() bool { return !p.finished() && p.may(access.ManageStructure) }

// shape runs work as one change to p's project: nothing said once done, or why not in the words that start with screen; a finished project
// changes nothing (AC-04.1). The error is the database's.
func (s site) shape(r *http.Request, p page, screen string, work func(changes.Change) error) (said, error) {
	if p.finished() {
		return said{refusal: screen + ".projectFinished"}, nil
	}
	err := s.change(r, p, work)
	refused, _ := errors.AsType[changes.Refusal](err)
	over, _ := refused.Detail.(string)
	refusal, err := refusalOf(screen, err)
	return said{refusal: refusal, values: []string{over}}, err
}

// answeredFound says whether what a page is about was found, having answered 500 for a database that failed and 404 for what was not.
func answeredFound(w http.ResponseWriter, r *http.Request, found bool, err error) bool {
	switch {
	case err != nil:
		failed(w)
	case !found:
		http.NotFound(w, r)
	}
	return found && err == nil
}
