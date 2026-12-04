// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// What the pages of a project's column sets and lists share (UC-013, redix-api #193 R9, R11): their rows, the gate of their changes, and the two
// themselves, which are named, renamed and deleted alike.

// shapeRow is a row of a list of the project's structure: what it is called, a word beside its name, the line under it, and the page that draws
// it in the details panel.
type shapeRow struct {
	id                          uuid.UUID
	name, chip, line, detailsAt string
}

// panelTarget is the details panel, as htmx is told to draw in it.
const panelTarget = "[id='web.details']"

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

// namedKind is what a project keeps by name, each opening into rows of its own: its column sets or its lists. Its key in namedKinds is its tab and
// starts its pages, its ids and its words.
type namedKind struct {
	opens  string
	read   func(ctx context.Context, p page, s site) ([]shapeRow, error)
	add    func(c changes.Change, name string, choices []string) (uuid.UUID, error)
	rename func(changes.Change, uuid.UUID, string) error
	remove func(changes.Change, uuid.UUID) error
}

var namedKinds = map[string]namedKind{
	"columnSets": {"/tab/setColumns?set=", setRows, func(c changes.Change, name string, _ []string) (uuid.UUID, error) {
		return structure.CreateSet(c, name)
	}, structure.RenameSet, structure.DeleteSet},
	"lists": {"/tab/listChoices?list=", listRows, structure.CreateList, structure.RenameList, structure.DeleteList},
}

// setRows is the project's column sets, each with how many columns it has and how many tables use it.
func setRows(ctx context.Context, p page, s site) ([]shapeRow, error) {
	sets, err := structure.SetsOf(ctx, s.Database.Queries(), p.project.ID)
	var rows []shapeRow
	for _, set := range sets {
		rows = append(rows, shapeRow{id: set.ID, name: set.Name, line: p.words.Of("columnSets.counts", strconv.Itoa(set.Columns), strconv.Itoa(set.Tables)),
			detailsAt: "/details/named/columnSets/" + set.ID.String()})
	}
	return rows, err
}

// listRows is the project's lists, each with its choices' names.
func listRows(ctx context.Context, p page, s site) ([]shapeRow, error) {
	lists, err := structure.ListsOf(ctx, s.Database.Queries(), p.project.ID)
	var rows []shapeRow
	for _, list := range lists {
		var names []string
		for _, choice := range list.Choices {
			names = append(names, choice.Name)
		}
		rows = append(rows, shapeRow{id: list.ID, name: list.Name, line: parts(names...), detailsAt: "/details/named/lists/" + list.ID.String()})
	}
	return rows, err
}

// rowIn is the row of rows with id, and whether there is one.
func rowIn(rows []shapeRow, id uuid.UUID) (shapeRow, bool) {
	at := slices.IndexFunc(rows, func(row shapeRow) bool { return row.id == id })
	if at < 0 {
		return shapeRow{}, false
	}
	return rows[at], true
}

// columnSetsTab is Column sets in its tab, for whoever shapes the structure.
func (s site) columnSetsTab(r *http.Request, p page) (templ.Component, error) {
	return s.namedTab(r, p, "columnSets")
}

// listsTab is Lists in its tab, for whoever shapes the structure.
func (s site) listsTab(r *http.Request, p page) (templ.Component, error) {
	return s.namedTab(r, p, "lists")
}

func (s site) namedTab(r *http.Request, p page, kind string) (templ.Component, error) {
	rows, err := namedKinds[kind].read(r.Context(), p, s)
	return namedList(p, kind, rows), err
}

// namedAsked is what a page of a column set or a list is about, by its path: the kind, its rows, and the one the path names, a row of no id for the
// new one; ok false once answered 404 for a kind or a row there is none of.
func (s site) namedAsked(w http.ResponseWriter, r *http.Request, p page) (rows []shapeRow, row shapeRow, ok bool) {
	kind, known := namedKinds[r.PathValue("kind")]
	if !known {
		http.NotFound(w, r)
		return nil, row, false
	}
	rows, err := kind.read(r.Context(), p, s)
	id, _ := uuid.Parse(r.PathValue("id"))
	row, found := rowIn(rows, id)
	return rows, row, answeredFound(w, r, found || r.PathValue("id") == "new", err)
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

// namedDetails is a column set or a list in the details panel, or a form of it: a new one (id new), Rename (asking=rename) and Delete asked first
// (asking=delete). 404 as shaper and namedAsked say.
func (s site) namedDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	_, row, ok := s.namedAsked(w, r, p)
	if !ok {
		return
	}
	kind, asking := r.PathValue("kind"), r.URL.Query().Get("asking")
	if row.id == uuid.Nil || asking == "rename" {
		draw(w, r, http.StatusOK, namedForm(p, kind, row, row.name, nil, said{}))
		return
	}
	draw(w, r, http.StatusOK, namedPanel(p, kind, row, said{asking: asking}))
}

// keepNamed keeps a new column set or list (POST /named/{kind}/new/add), Rename (…/{id}/rename) or Delete (…/{id}/delete) through the rule the
// app's route runs, and answers its panel, the list of its kind beside it, or that list alone once deleted; refused, the form or the panel says
// why. 404 for an action there is none of.
func (s site) keepNamed(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	rows, row, ok := s.namedAsked(w, r, p)
	if !ok {
		return
	}
	kind, action, name, choices := r.PathValue("kind"), r.PathValue("action"), r.PostFormValue("name"), typedChoices(r.PostForm)
	if (row.id == uuid.Nil) != (action == "add") || !slices.Contains([]string{"add", "rename", "delete"}, action) {
		http.NotFound(w, r)
		return
	}
	keeps, id := namedKinds[kind], row.id
	answer, err := s.shape(r, p, kind, func(c changes.Change) (err error) {
		switch action {
		case "add":
			id, err = keeps.add(c, name, choices)
		case "rename":
			err = keeps.rename(c, id, name)
		default:
			err = keeps.remove(c, id)
		}
		return err
	})
	if err == nil && answer.refusal == "" {
		rows, err = keeps.read(r.Context(), p, s)
		row, _ = rowIn(rows, id)
	}
	switch {
	case err != nil:
		failed(w)
	case answer.refusal != "" && action == "delete":
		draw(w, r, http.StatusOK, namedPanel(p, kind, row, answer))
	case answer.refusal != "":
		draw(w, r, http.StatusOK, namedForm(p, kind, row, name, choices, answer))
	case action == "delete":
		draw(w, r, http.StatusOK, namedBeside(p, kind, rows))
	default:
		draw(w, r, http.StatusOK, namedPanel(p, kind, row, said{}), namedBeside(p, kind, rows))
	}
}
