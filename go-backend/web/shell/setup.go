// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package shell

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
)

// What the setup pages share - Items and Columns (UC-012, UC-013, redix-api #196 R1 to R6): the gate of their changes, and the one popup every form
// of theirs opens in, the details panel showing only the row clicked (R12).

// PanelTarget is the details panel, and PopupTarget the shell's popup, as htmx is told to draw in them.
const (
	PanelTarget = "[id='web.details']"
	PopupTarget = "[id='web.popup']"
)

// popupFollows opens the shell's popup once a form is drawn in it, and closes it once an answer leaves it empty: a form kept closes its popup
// (redix-api #196 R12). A constant of our own, holding no person's data.
const popupFollows = `if (event.detail.target !== this) return; if (!this.hasChildNodes()) { if (this.open) this.close() } else if (!this.open) this.showModal()`

// ClosePopup closes the popup it is pressed in, as Escape does: its ✕ and Cancel. A constant of our own, holding no person's data.
const ClosePopup = `this.closest('dialog').close()`

// Shaper is a route for whoever shapes the project open in it: handle runs only once shapes lets the page's caller (redix-api #156).
func (s Site) Shaper(needs access.Permission, handle func(http.ResponseWriter, *http.Request, Page)) http.HandlerFunc {
	return s.Working(func(w http.ResponseWriter, r *http.Request, p Page) {
		if s.Shapes(w, r, p, needs) {
			handle(w, r, p)
		}
	})
}

// Shapes is whether p's caller shapes the project open in it, false once the answer says why not: 404 with no project open or a form that cannot
// be read, 404 to a page asked for without SeeStructure, and 403 to a change without needs, the action's own permission (redix-api #208 R3).
func (s Site) Shapes(w http.ResponseWriter, r *http.Request, p Page, needs access.Permission) bool {
	if r.Method == http.MethodGet {
		needs = access.SeeStructure
	}
	may := p.May(needs)
	if !p.InProject() || r.ParseForm() != nil || (!may && r.Method == http.MethodGet) {
		http.NotFound(w, r)
		return false
	}
	if !may {
		s.Forbidden(w, r, p, needs)
	}
	return may
}

// Shape runs work as one change to p's project: nothing said once done, or why not in the words that start with screen; a finished project
// changes nothing (AC-04.1). The error is the database's.
func (s Site) Shape(r *http.Request, p Page, screen string, work func(changes.Change) error) (Said, error) {
	err := s.Change(r, p, work)
	refused, _ := errors.AsType[changes.Refusal](err)
	over, _ := refused.Detail.(string)
	refusal, err := RefusalOf(screen, err)
	return Said{Refusal: refusal, Values: []string{over}}, err
}

// AnsweredFound says whether what a page is about was found, having answered 500 for a database that failed and 404 for what was not.
func AnsweredFound(w http.ResponseWriter, r *http.Request, found bool, err error) bool {
	switch {
	case err != nil:
		Failed(w, r, err)
	case !found:
		http.NotFound(w, r)
	}
	return found && err == nil
}
