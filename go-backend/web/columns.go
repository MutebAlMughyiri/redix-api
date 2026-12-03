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

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// setShown is a set's Columns as the app's screen shows them (UC-013): the set, its columns in order, and the project's lists, which a new column
// may hold.
type setShown struct {
	set     structure.Set
	columns []structure.Column
	lists   []structure.ProjectList
}

// path is the page that keeps the set's columns.
func (s setShown) path() string { return "/column-set/" + s.set.ID.String() }

// columnOf is the column with columnID, and whether the set has one.
func (s setShown) columnOf(columnID uuid.UUID) (structure.Column, bool) {
	at := slices.IndexFunc(s.columns, func(column structure.Column) bool { return column.ID == columnID })
	if at < 0 {
		return structure.Column{}, false
	}
	return s.columns[at], true
}

// detailsAt is the page that draws column in the details panel.
func (s setShown) detailsAt(column structure.Column) string {
	return "/details/column-set/" + s.set.ID.String() + "/" + column.ID.String()
}

// rows is the set's columns, the date and the amount marked fixed.
func (s setShown) rows(p page) []shapeRow {
	var rows []shapeRow
	for _, column := range s.columns {
		fixed := ""
		if column.Holds.IsFixed() {
			fixed = p.words.Of("columns.fixed")
		}
		rows = append(rows, shapeRow{id: column.ID, name: column.Name, chip: fixed, line: s.columnLine(p, column), detailsAt: s.detailsAt(column)})
	}
	return rows
}

// columnLine is what a column's row says under its name: what it holds, a list by its name, required or optional, in reports.
func (s setShown) columnLine(p page, column structure.Column) string {
	required, inReports := p.words.Of("columns.optional"), ""
	if column.IsRequired {
		required = p.words.Of("columns.required")
	}
	if column.ShowInReports {
		inReports = p.words.Of("columns.inReports")
	}
	return parts(s.held(p, column), required, inReports)
}

// held says what a column holds, a list of the project's by its name.
func (s setShown) held(p page, column structure.Column) string {
	said := p.words.Of(holdsWord(column.Holds))
	for _, list := range s.lists {
		if list.ID == column.ListID {
			said += ": " + list.Name
		}
	}
	return said
}

// holdsWord is the word of what a column holds: text is columns.typeText.
func holdsWord(holds structure.Holds) string { return wordOf("columns.type", holds.Name()) }

// holdsGroup is a group of New column's choice of what it holds: its word and what it offers.
type holdsGroup struct {
	word    string
	choices []holdsChoice
}

// holdsChoice is one thing a new column may hold: what it sends, its name, and whether a column of the set holds it already, which a set does once.
type holdsChoice struct {
	value, name string
	taken       bool
}

// holdsGroups is what a new column may hold, grouped as the app's choice groups it (redix-api #193 R3): values, lists - the project's own, by
// name, then what the project keeps -, and the rest of the entry.
func (s setShown) holdsGroups(p page) []holdsGroup {
	values, lists, entry := holdsGroup{word: "columns.holdsValues"}, holdsGroup{word: "columns.holdsLists"}, holdsGroup{word: "columns.holdsEntry"}
	for _, list := range s.lists {
		lists.choices = append(lists.choices, holdsChoice{value: list.ID.String(), name: list.Name})
	}
	for _, holds := range structure.OfferedHolds {
		_, taken := structure.Held(s.columns, holds)
		choice := holdsChoice{value: holds.Name(), name: p.words.Of(holdsWord(holds)), taken: taken && !holds.IsValue()}
		switch {
		case holds == structure.List:
		case holds.IsValue():
			values.choices = append(values.choices, choice)
		case holds == structure.Description || holds == structure.File:
			entry.choices = append(entry.choices, choice)
		default:
			lists.choices = append(lists.choices, choice)
		}
	}
	return []holdsGroup{values, lists, entry}
}

// typedColumn is the column New column's form typed: what it holds is named, or is a list of the project's by its id.
func typedColumn(r *http.Request) structure.ColumnRequest {
	typed := structure.ColumnRequest{Name: r.PostFormValue("name"), IsRequired: r.PostFormValue("required") == "on", ShowInReports: r.PostFormValue("reports") == "on"}
	if listID, err := uuid.Parse(r.PostFormValue("holds")); err == nil {
		typed.Holds, typed.ListID = structure.List, listID
	} else {
		typed.Holds, _ = structure.HoldsNamed(r.PostFormValue("holds"))
	}
	return typed
}

// setOf is setID's Columns, read through the rules the app's routes answer; found false for a set the project does not hold. The error is the
// database's.
func (s site) setOf(ctx context.Context, p page, setID uuid.UUID) (shown setShown, found bool, err error) {
	read := s.Database.Queries()
	sets, err := structure.SetsOf(ctx, read, p.project.ID)
	columns, columnsErr := structure.ColumnsOf(ctx, read, p.project.ID)
	lists, listsErr := structure.ListsOf(ctx, read, p.project.ID)
	at := slices.IndexFunc(sets, func(set structure.Set) bool { return set.ID == setID })
	if err := errors.Join(err, columnsErr, listsErr); err != nil || at < 0 {
		return setShown{}, false, err
	}
	return setShown{set: sets[at], columns: columns[setID], lists: lists}, true, nil
}

// columnsTab is a set's Columns in its tab (UC-013, redix-api #174, #193), opened from the set's panel or a table's. A set the project does not
// hold leaves the tab empty.
func (s site) columnsTab(r *http.Request, p page) (templ.Component, error) {
	setID, _ := uuid.Parse(r.URL.Query().Get("set"))
	shown, _, err := s.setOf(r.Context(), p, setID)
	return columnsList(p, shown, ""), err
}

// columnAsked is the set a column's page is about and the column its path names, an empty one for a new one; ok false once answered 404 for a set
// or a column there is none of.
func (s site) columnAsked(w http.ResponseWriter, r *http.Request, p page) (shown setShown, column structure.Column, ok bool) {
	setID, _ := uuid.Parse(r.PathValue("set"))
	columnID, _ := uuid.Parse(r.PathValue("id"))
	shown, found, err := s.setOf(r.Context(), p, setID)
	column, columnFound := shown.columnOf(columnID)
	return shown, column, answeredFound(w, r, found && (columnFound || r.PathValue("id") == "new"), err)
}

// columnDetails is a column in the details panel, or a form of it as the app's dialogs ask it: New column (id new), Edit (asking=edit), and Delete
// asked first (asking=delete). 404 as shaper and columnAsked say.
func (s site) columnDetails(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, column, ok := s.columnAsked(w, r, p)
	if !ok {
		return
	}
	switch asking := r.URL.Query().Get("asking"); {
	case column.ID == uuid.Nil:
		draw(w, r, http.StatusOK, columnForm(p, shown, structure.Column{ShowInReports: true}, "", said{}))
	case asking == "edit":
		draw(w, r, http.StatusOK, columnForm(p, shown, column, "", said{}))
	case asking == "delete":
		question, err := s.removeQuestion(r.Context(), p, shown, column)
		if err != nil {
			failed(w)
			return
		}
		draw(w, r, http.StatusOK, columnPanel(p, shown, column, said{}, question...))
	default:
		draw(w, r, http.StatusOK, columnPanel(p, shown, column, said{}))
	}
}

// removeQuestion is what removing column asks, as the app's question does (R7, G1): values it keeps go, from so many tables and entries; what an
// entry keeps in its own place stays; and an account's says that new entries will move none.
func (s site) removeQuestion(ctx context.Context, p page, shown setShown, column structure.Column) ([]string, error) {
	use, err := entries.UseOf(changes.Change{Ctx: ctx, Q: s.Database.Queries(), ProjectID: p.project.ID}, shown.set.ID, column.ID)
	if column.Holds.IsValue() {
		return []string{p.words.Of("columns.removeValues", column.Name, strconv.Itoa(use.Tables), strconv.Itoa(use.Entries))}, err
	}
	question := []string{p.words.Of("columns.removeFact", column.Name, strconv.Itoa(use.Entries))}
	if column.Holds == structure.Account {
		question = append(question, p.words.Of("columns.removeAccount"))
	}
	return question, err
}

// keepColumn keeps New column (POST /column-set/{set}/new/add), Edit column (…/{id}/edit) or Delete (…/{id}/delete) through the rule the app's
// route runs, and answers the column's panel, Columns beside it; refused, the form or the panel says why in the app's words. 404 for an action
// there is none of.
func (s site) keepColumn(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	shown, column, ok := s.columnAsked(w, r, p)
	if !ok {
		return
	}
	action, typed, setID := r.PathValue("action"), typedColumn(r), shown.set.ID
	if column.Holds.IsFixed() {
		typed.IsRequired, typed.ShowInReports = column.IsRequired, column.ShowInReports
	}
	if (column.ID == uuid.Nil) != (action == "add") || !slices.Contains([]string{"add", "edit", "delete"}, action) {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "columns", func(c changes.Change) error {
		switch action {
		case "add":
			return structure.CreateColumn(c, setID, typed)
		case "edit":
			return structure.EditColumn(c, setID, column.ID, structure.EditRequest{Name: typed.Name, IsRequired: typed.IsRequired, ShowInReports: typed.ShowInReports})
		}
		return entries.DeleteColumn(c, setID, column.ID)
	})
	if err == nil && answer.refusal == "" {
		shown, _, err = s.setOf(r.Context(), p, setID)
	}
	switch {
	case err != nil:
		failed(w)
	case answer.refusal != "" && action == "delete":
		draw(w, r, http.StatusOK, columnPanel(p, shown, column, answer))
	case answer.refusal != "":
		column.Name, column.IsRequired, column.ShowInReports = typed.Name, typed.IsRequired, typed.ShowInReports
		draw(w, r, http.StatusOK, columnForm(p, shown, column, r.PostFormValue("holds"), answer))
	case action == "delete":
		draw(w, r, http.StatusOK, columnsBeside(p, shown))
	default:
		kept, found := shown.columnOf(column.ID)
		if !found {
			kept = shown.columns[len(shown.columns)-1]
		}
		draw(w, r, http.StatusOK, columnPanel(p, shown, kept, said{}), columnsBeside(p, shown))
	}
}

// reorderColumns keeps the order a drag or Alt+Up and Alt+Down left a set's columns in, through structure.ReorderColumns (redix-api #174 D1), and
// draws Columns again; refused, it says why above the list.
func (s site) reorderColumns(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	setID, _ := uuid.Parse(r.PathValue("set"))
	if _, found, err := s.setOf(r.Context(), p, setID); !answeredFound(w, r, found, err) {
		return
	}
	answer, err := s.shape(r, p, "columns", func(c changes.Change) error { return structure.ReorderColumns(c, setID, postedIDs(r)) })
	shown, _, readErr := s.setOf(r.Context(), p, setID)
	if errors.Join(err, readErr) != nil {
		failed(w)
		return
	}
	draw(w, r, http.StatusOK, columnsList(p, shown, answer.refusal))
}
