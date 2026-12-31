// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package web

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/a-h/templ"
	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/translations"
)

// columnsShown is the project's Columns as the page shows them (UC-013, redix-api #196 R2, D3): every column in the one order every table and Add
// entry follow, and the tables ticking each, by their names.
type columnsShown struct {
	columns []structure.Column
	tables  map[uuid.UUID][]string
}

// columnOf is the column with columnID, and whether the project has one.
func (s columnsShown) columnOf(columnID uuid.UUID) (structure.Column, bool) {
	at := slices.IndexFunc(s.columns, func(column structure.Column) bool { return column.ID == columnID })
	if at < 0 {
		return structure.Column{}, false
	}
	return s.columns[at], true
}

// kinds are what a new column may hold, in the order its popup offers them: a value of its own, a toggle among them (redix-api #211 R1), or a fact
// of the entry no column of the project holds yet (D3, G4), the movement type once removed (redix-api #211 D7); the fixed ones every project holds
// from its approval.
func (s columnsShown) kinds() []structure.Holds {
	return slices.DeleteFunc([]structure.Holds{structure.Text, structure.Number, structure.Money, structure.Date, structure.List, structure.Toggle, structure.Supplier,
		structure.PaymentMethod, structure.File, structure.Agreement, structure.Movement}, func(kind structure.Holds) bool {
		_, held := structure.Held(s.columns, kind)
		return held && !kind.IsValue()
	})
}

// kindOf says what column holds, a list with its choices' names.
func kindOf(p page, column structure.Column) string {
	said := p.words.Of(column.Holds.Word())
	if column.Holds != structure.List || len(column.Choices) == 0 {
		return said
	}
	var names []string
	for _, choice := range column.Choices {
		names = append(names, choice.Name)
	}
	return labelled(said, strings.Join(names, p.words.Of(translations.CommonListSeparator)))
}

// columnsOf is the project's Columns, read through the rules the app's routes answer. The error is the database's.
func (s site) columnsOf(ctx context.Context, p page) (columnsShown, error) {
	read := s.Database.Queries()
	columns, err := structure.ProjectColumnsOf(ctx, read, p.project.ID)
	items, itemsErr := structure.ItemsOf(ctx, read, p.project.ID, p.caller.Language)
	shown := columnsShown{columns: columns, tables: map[uuid.UUID][]string{}}
	for _, item := range items {
		for _, table := range item.Tables {
			for _, tick := range table.Columns {
				shown.tables[tick.ColumnID] = append(shown.tables[tick.ColumnID], structure.TableName(table.Title, item.Name))
			}
		}
	}
	return shown, errors.Join(err, itemsErr)
}

// columnsTab is Columns in its tab (UC-013, redix-api #196 R2), for whoever holds seeStructure.
func (s site) columnsTab(r *http.Request, p page) (templ.Component, error) {
	shown, err := s.columnsOf(r.Context(), p)
	return columnsList(p, shown, ""), err
}

// columnAsked is the project's Columns and the column the path names, an empty one for a new one; ok false once answered 404 for a column there is
// none of.
func (s site) columnAsked(w http.ResponseWriter, r *http.Request, p page) (shown columnsShown, column structure.Column, ok bool) {
	shown, err := s.columnsOf(r.Context(), p)
	if err != nil {
		failed(w, r, err)
		return columnsShown{}, structure.Column{}, false
	}
	columnID, _ := uuid.Parse(r.PathValue("id"))
	column, found := shown.columnOf(columnID)
	return shown, column, answeredFound(w, r, found || r.PathValue("id") == "new", nil)
}

// columnDetails is a column in the details panel (GET /details/column/{id}). 404 as shaper and columnAsked say.
func (s site) columnDetails(w http.ResponseWriter, r *http.Request, p page) {
	if shown, column, ok := s.columnAsked(w, r, p); ok && column.ID != uuid.Nil {
		draw(w, r, http.StatusOK, columnPanel(p, shown, column))
	} else if ok {
		http.NotFound(w, r)
	}
}

// columnTyped is a column as its popup typed it: its name, what it holds, whether reports print it, and a list column's choices in order.
type columnTyped struct {
	name          string
	holds         structure.Holds
	showInReports bool
	choices       []structure.Choice
}

// typedColumnOf is the column form typed, column's own when it was not typed yet; a press adds an empty choice, or takes the at-th away. A new
// list column opens with one empty choice, as the app's dialog does (findings row 464).
func typedColumnOf(form url.Values, column structure.Column) columnTyped {
	if form.Get("typed") != "on" {
		return columnTyped{name: column.Name, holds: column.Holds, showInReports: column.ShowInReports || column.ID == uuid.Nil,
			choices: column.Choices}
	}
	typed := columnTyped{name: form.Get("name"), holds: column.Holds, showInReports: form.Get("reports") == "on" || column.Holds.IsAlwaysPrinted()}
	if column.ID == uuid.Nil {
		typed.holds, _ = structure.HoldsNamed(form.Get("holds"))
	}
	names := form["choiceName"]
	for at, id := range form["choiceId"] {
		if at < len(names) {
			choiceID, _ := uuid.Parse(id)
			typed.choices = append(typed.choices, structure.Choice{ID: choiceID, Name: names[at], IsOffered: choiceID == uuid.Nil || slices.Contains(form["offered"], id)})
		}
	}
	at, _ := strconv.Atoi(form.Get("at"))
	switch form.Get("press") {
	case "addChoice":
		typed.choices = append(typed.choices, structure.Choice{IsOffered: true})
	case "removeChoice":
		if at >= 0 && at < len(typed.choices) && typed.choices[at].ID == uuid.Nil {
			typed.choices = slices.Delete(typed.choices, at, at+1)
		}
	case "":
		if column.ID == uuid.Nil && typed.holds == structure.List && len(typed.choices) == 0 {
			typed.choices = []structure.Choice{{IsOffered: true}}
		}
	}
	return typed
}

// columnPopup is a column's popup (GET /popup/column/{id}): New column (id new), its Edit, or, asking=remove, its removal asked first with what it
// takes (R7, G3); drawn again as typed once its kind changes or a choice is added or taken away. 404 as shaper and columnAsked say.
func (s site) columnPopup(w http.ResponseWriter, r *http.Request, p page) {
	shown, column, ok := s.columnAsked(w, r, p)
	if !ok {
		return
	}
	if r.Form.Get("asking") == "remove" && column.ID != uuid.Nil {
		question, err := s.removeQuestion(r.Context(), p, shown, column)
		if answeredFound(w, r, true, err) {
			draw(w, r, http.StatusOK, columnRemoval(p, column, question, said{}))
		}
		return
	}
	draw(w, r, http.StatusOK, columnForm(p, shown, column, typedColumnOf(r.Form, column), said{}))
}

// removeQuestion is what removing column asks, as the app's question does (R7, G3): the tables it goes from and the entries whose value of it goes;
// what an entry keeps in its own place stays.
func (s site) removeQuestion(ctx context.Context, p page, shown columnsShown, column structure.Column) ([]string, error) {
	use, err := entries.UseOf(changes.Change{Ctx: ctx, Q: s.Database.Queries(), ProjectID: p.project.ID}, column.ID, uuid.Nil)
	if err != nil {
		return nil, err
	}
	tables := parts(shown.tables[column.ID]...)
	if column.Holds.IsValue() {
		return []string{p.words.Of(translations.ColumnsRemoveValues, column.Name, strconv.Itoa(use.Tables), strconv.Itoa(use.Entries)), tables}, nil
	}
	return []string{p.words.Of(translations.ColumnsRemoveFact, column.Name, strconv.Itoa(use.Entries)), tables}, nil
}

// columnNeeds is the permission each of a column's actions asks (redix-api #208 R3).
var columnNeeds = map[string]access.Permission{"add": access.AddColumns, "edit": access.EditColumns, "remove": access.DeleteColumns}

// keepColumn keeps a new column (POST /column/new/add), a column's Edit (…/{id}/edit) or its removal (…/{id}/remove) through the rule the app's route
// runs, in one change, and closes the popup, Columns beside it and the column's panel, none once removed; refused, the popup says why, as typed. 404
// for an action there is none of.
func (s site) keepColumn(w http.ResponseWriter, r *http.Request, p page) {
	if !s.shapes(w, r, p, columnNeeds[r.PathValue("action")]) {
		return
	}
	shown, column, ok := s.columnAsked(w, r, p)
	if !ok {
		return
	}
	action, typed, id := r.PathValue("action"), typedColumnOf(r.PostForm, column), column.ID
	if (column.ID == uuid.Nil) != (action == "add") || !slices.Contains([]string{"add", "edit", "remove"}, action) {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "columns", func(c changes.Change) (err error) {
		switch action {
		case "add":
			id, err = structure.AddColumn(c, structure.ColumnRequest{Name: typed.name, Holds: typed.holds, ShowInReports: typed.showInReports,
				Choices: typed.choiceNames()})
			return err
		case "edit":
			return editColumn(c, column, typed)
		}
		return entries.DeleteColumn(c, column.ID)
	})
	if err == nil && answer.refusal == "" {
		shown, err = s.columnsOf(r.Context(), p)
	}
	if err != nil {
		failed(w, r, err)
		return
	}
	kept, found := shown.columnOf(id)
	switch {
	case answer.refusal != "" && action == "remove":
		draw(w, r, http.StatusOK, columnRemoval(p, column, nil, answer))
	case answer.refusal != "":
		draw(w, r, http.StatusOK, columnForm(p, shown, column, typed, answer))
	case found:
		draw(w, r, http.StatusOK, popupClosed(), contentBeside(p, "columns", columnsList(p, shown, "")), besidePanel(columnPanel(p, shown, kept)))
	default:
		draw(w, r, http.StatusOK, popupClosed(), contentBeside(p, "columns", columnsList(p, shown, "")), detailsPanel(true))
	}
}

// choiceNames is the names of the choices typed for a new column, in order; structure.AddColumn leaves an empty one out (D4).
func (t columnTyped) choiceNames() []string {
	names := make([]string, 0, len(t.choices))
	for _, choice := range t.choices {
		names = append(names, choice.Name)
	}
	return names
}

// editColumn keeps column as typed: its name and whether reports print it, each choice it holds renamed or stopped, and the new ones added after them
// (D4, D5).
func editColumn(c changes.Change, column structure.Column, typed columnTyped) error {
	if err := structure.EditColumn(c, column.ID, structure.EditRequest{Name: typed.name, ShowInReports: typed.showInReports}); err != nil {
		return err
	}
	for _, choice := range typed.choices {
		at := slices.IndexFunc(column.Choices, func(held structure.Choice) bool { return held.ID == choice.ID })
		switch {
		case choice.ID == uuid.Nil && strings.TrimSpace(choice.Name) != "":
			if err := structure.CreateChoice(c, column.ID, structure.ChoiceRequest{Name: choice.Name}); err != nil {
				return err
			}
		case at >= 0 && column.Choices[at] != choice:
			if err := structure.EditChoice(c, column.ID, choice.ID, structure.ChoiceRequest{Name: choice.Name, IsOffered: choice.IsOffered}); err != nil {
				return err
			}
		}
	}
	return nil
}

// reorderColumns keeps the order a drag or Alt+Up and Alt+Down left the project's columns in (POST /column/reorder), or a list column's choices
// (POST /column/{id}/choices/reorder), through structure.ReorderColumns and structure.ReorderChoices (redix-api #174 D1, #196 D3), and draws Columns
// again; refused, it says why above the rows.
func (s site) reorderColumns(w http.ResponseWriter, r *http.Request, p page) {
	columnID, err := uuid.Parse(r.PathValue("id"))
	ofChoices := r.PathValue("id") != ""
	if ofChoices && err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.shape(r, p, "columns", func(c changes.Change) error {
		if ofChoices {
			return structure.ReorderChoices(c, columnID, postedIDs(r))
		}
		return structure.ReorderColumns(c, postedIDs(r))
	})
	shown, readErr := s.columnsOf(r.Context(), p)
	if failure := errors.Join(err, readErr); failure != nil {
		failed(w, r, failure)
		return
	}
	draw(w, r, http.StatusOK, columnsList(p, shown, answer.refusal))
}

// columnRemoveRefusal is why column's Remove stands gray, "" while it may be removed: a fixed column never is (BR-20, R7), then DeleteColumns or a
// finished project.
func columnRemoveRefusal(p page, column structure.Column) string {
	if column.Holds.IsFixed() {
		return p.words.Of(translations.ColumnsFixedColumn)
	}
	return p.refusal(access.DeleteColumns)
}
