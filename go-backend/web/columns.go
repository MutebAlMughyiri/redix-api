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
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/statement"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// setShown is a set's Columns as the app's page shows them (UC-013, redix-api #193 R45): the set, its columns in order, the project's lists, which a new
// column may offer, the project's today, which the printed table shows, and what the page is asking.
type setShown struct {
	set     structure.Set
	columns []structure.Column
	lists   []structure.ProjectList
	today   string
	asking  columnsAsking
}

// columnsAsking is what a set's Columns asks beside its columns: the name of a new column of a value, or a new list's name and choices, adding naming
// which; a new name of the column naming; whether to delete the column deleting, in question's words. What was typed and refused is drawn again.
type columnsAsking struct {
	adding, name     string
	choices          []string
	naming, deleting uuid.UUID
	question         []string
	refused          said
}

// path is the page that keeps the set's columns, and draws them asking.
func (s setShown) path() string { return "/column-set/" + s.set.ID.String() }

// columnOf is the column with columnID, and whether the set has one.
func (s setShown) columnOf(columnID uuid.UUID) (structure.Column, bool) {
	at := slices.IndexFunc(s.columns, func(column structure.Column) bool { return column.ID == columnID })
	if at < 0 {
		return structure.Column{}, false
	}
	return s.columns[at], true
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

// offers says whether a column of the set offers list already.
func (s setShown) offers(list structure.ProjectList) bool {
	return slices.ContainsFunc(s.columns, func(column structure.Column) bool { return column.ListID == list.ID })
}

// holds says whether a column of the set holds what already.
func (s setShown) holds(what structure.Holds) bool {
	_, held := structure.Held(s.columns, what)
	return held
}

// printed is the columns a table of the set prints, in its order, its amount last, as the reports print it (R55).
func (s setShown) printed() []structure.Column {
	printed := slices.DeleteFunc(slices.Clone(s.columns), func(column structure.Column) bool {
		return !column.ShowInReports || column.Holds == structure.EntryAmount
	})
	amount, _ := structure.Held(s.columns, structure.EntryAmount)
	return append(printed, amount)
}

// sample is what the printed table shows of column for an entry of movement: its date, its movement type and its amount; anything else is yet to come.
func sample(p page, column structure.Column, movement structure.MovementType, today string) string {
	switch column.Holds {
	case structure.EntryDate:
		return today
	case structure.Movement:
		return p.words.Of(movement.Word())
	case structure.EntryAmount:
		return statement.Money(movement.Kept(fixed.Counted(sampleAmount)).Number())
	}
	return "…"
}

// sampleAmount is the amount of each entry the printed table shows.
const sampleAmount = fixed.Number(1000000)

// entryFacts are the parts of an entry a column is added for with one tap, in their order (R51), and factName the word of the name each starts with.
var entryFacts = []structure.Holds{structure.Description, structure.Supplier, structure.PaymentMethod, structure.File, structure.Agreement}

func factName(holds structure.Holds) string {
	if holds == structure.Description || holds == structure.Agreement {
		return holdsWord(holds)
	}
	return wordOf("columns.name", holds.Name())
}

// columnValues are the values a column is added for with its name alone, in their order (R52).
var columnValues = []structure.Holds{structure.Text, structure.Number, structure.Money, structure.Date}

// holdsWord is the word of what a column holds: text is columns.typeText.
func holdsWord(holds structure.Holds) string { return wordOf("columns.type", holds.Name()) }

// typedColumn is the column a form or a tap typed: what it holds is named, or is a list of the project's by its id.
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
	return setShown{set: sets[at], columns: columns[setID], lists: lists, today: s.today(p)}, true, nil
}

// columnsTab is a set's Columns in its tab (UC-013, redix-api #193 R45), opened from the set's panel or a table's. A set the project does not hold leaves
// the tab empty.
func (s site) columnsTab(r *http.Request, p page) (templ.Component, error) {
	setID, _ := uuid.Parse(r.URL.Query().Get("set"))
	shown, _, err := s.setOf(r.Context(), p, setID)
	return columnsList(p, shown), err
}

// askColumns draws a set's Columns again, asking what its query says (GET /column-set/{set}), and nothing beside them: the form a table is asked in, open
// in the details panel, keeps what is typed (R57).
func (s site) askColumns(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	setID, _ := uuid.Parse(r.PathValue("set"))
	shown, found, err := s.setOf(r.Context(), p, setID)
	shown.asking.adding = r.Form.Get("adding")
	shown.asking.naming, _ = uuid.Parse(r.Form.Get("naming"))
	deleting, _ := uuid.Parse(r.Form.Get("deleting"))
	if column, isOne := shown.columnOf(deleting); isOne && err == nil {
		shown.asking.deleting = deleting
		shown.asking.question, err = s.removeQuestion(r.Context(), p, shown, column)
	}
	if answeredFound(w, r, found, err) {
		draw(w, r, http.StatusOK, columnsList(p, shown))
	}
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

// removeQuestion is what removing column asks, as the app's question does (R7, G1): values it keeps go, from so many tables and entries; what an
// entry keeps in its own place stays.
func (s site) removeQuestion(ctx context.Context, p page, shown setShown, column structure.Column) ([]string, error) {
	use, err := entries.UseOf(changes.Change{Ctx: ctx, Q: s.Database.Queries(), ProjectID: p.project.ID}, shown.set.ID, column.ID)
	if column.Holds.IsValue() {
		return []string{p.words.Of("columns.removeValues", column.Name, strconv.Itoa(use.Tables), strconv.Itoa(use.Entries))}, err
	}
	return []string{p.words.Of("columns.removeFact", column.Name, strconv.Itoa(use.Entries))}, err
}

// keepColumn keeps a new column (POST /column-set/{set}/new/add), a column's name and switches (…/{id}/edit) or Delete (…/{id}/delete) through the
// rule the app's route runs, and answers Columns; refused, it says why above the rows. 404 for an action there is none of.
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
	asking := columnsAsking{refused: answer}
	if answer.refusal != "" && action == "add" && slices.Contains(columnValues, typed.Holds) {
		asking.adding, asking.name = typed.Holds.Name(), typed.Name
	}
	s.drawColumns(w, r, p, setID, asking, err)
}

// addListColumn keeps a new list with its choices and a column of it, named as it, in one change (POST /column-set/{set}/list, R53), and answers
// Columns; refused, the list's form says why, as typed.
func (s site) addListColumn(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	setID, _ := uuid.Parse(r.PathValue("set"))
	name, choices := r.PostFormValue("name"), typedChoices(r.PostForm)
	answer, err := s.shape(r, p, "lists", func(c changes.Change) error {
		return structure.CreateListColumn(c, setID, name, choices)
	})
	asking := columnsAsking{refused: answer}
	if answer.refusal != "" {
		asking.adding, asking.name, asking.choices = structure.List.Name(), name, choices
	}
	s.drawColumns(w, r, p, setID, asking, err)
}

// drawColumns answers the Columns of setID as they are kept now, asking asking; err is what keeping them met.
func (s site) drawColumns(w http.ResponseWriter, r *http.Request, p page, setID uuid.UUID, asking columnsAsking, err error) {
	shown, found, readErr := s.setOf(r.Context(), p, setID)
	if !answeredFound(w, r, found, errors.Join(err, readErr)) {
		return
	}
	shown.asking = asking
	draw(w, r, http.StatusOK, columnsList(p, shown))
}

// reorderColumns keeps the order a drag or Alt+Up and Alt+Down left a set's columns in, through structure.ReorderColumns (redix-api #174 D1), and
// draws Columns again; refused, it says why above the rows.
func (s site) reorderColumns(w http.ResponseWriter, r *http.Request) {
	p, ok := s.shaper(w, r)
	if !ok {
		return
	}
	setID, _ := uuid.Parse(r.PathValue("set"))
	answer, err := s.shape(r, p, "columns", func(c changes.Change) error { return structure.ReorderColumns(c, setID, postedIDs(r)) })
	s.drawColumns(w, r, p, setID, columnsAsking{refused: answer}, err)
}
