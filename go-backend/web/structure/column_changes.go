// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
	"github.com/MutebAlMughyiri/redix-api/go-backend/web/shell"
)

// columnAction is New column, a column's Edit or its removal, on a route of its own: the permission it asks (redix-api #208 R3), the rule the
// app's route runs, answering the column's id, and whether it adds a column or removes one (findings row 776).
type columnAction struct {
	path          string
	needs         access.Permission
	act           func(c changes.Change, column structure.Column, typed columnTyped) (uuid.UUID, error)
	adds, removes bool
}

// newColumn is what New column posts, on the path of a column still new.
var newColumn = columnAction{path: "add", needs: access.AddColumns, adds: true, act: func(c changes.Change, _ structure.Column, typed columnTyped) (uuid.UUID, error) {
	return structure.AddColumn(c, structure.ColumnRequest{Name: typed.name, Holds: typed.holds, ShowInReports: typed.showInReports, Choices: typed.choiceNames()})
}}

// columnActions are what a column's popup does to the column the path names.
var columnActions = []columnAction{
	{path: "edit", needs: access.EditColumns, act: func(c changes.Change, column structure.Column, typed columnTyped) (uuid.UUID, error) {
		return column.ID, editColumn(c, column, typed)
	}},
	{path: "remove", needs: access.DeleteColumns, removes: true, act: func(c changes.Change, column structure.Column, _ columnTyped) (uuid.UUID, error) {
		return column.ID, entries.DeleteColumn(c, column.ID)
	}},
}

// keepColumn keeps a new column (POST /column/new/add), a column's Edit (…/{id}/edit) or its removal (…/{id}/remove) through the rule the app's route
// runs, in one change, and closes the popup, Columns beside it and the column's panel, none once removed; refused, the popup says why, as typed. 404
// for New column on a column there is, or another action on one still new.
func (s site) keepColumn(action columnAction) func(http.ResponseWriter, *http.Request, shell.Page) {
	return func(w http.ResponseWriter, r *http.Request, p shell.Page) {
		if !s.Shapes(w, r, p, action.needs) {
			return
		}
		shown, column, ok := s.columnAsked(w, r, p)
		if !ok {
			return
		}
		typed, id := typedColumnOf(r.PostForm, column), column.ID
		if (column.ID == uuid.Nil) != action.adds {
			http.NotFound(w, r)
			return
		}
		answer, err := s.Shape(r, p, "columns", func(c changes.Change) (err error) {
			id, err = action.act(c, column, typed)
			return err
		})
		if err == nil && answer.Refusal == "" {
			shown, err = s.columnsOf(r.Context(), p)
		}
		if err != nil {
			shell.Failed(w, r, err)
			return
		}
		kept, found := shown.columnOf(id)
		switch {
		case answer.Refusal != "" && action.removes:
			shell.Draw(w, r, http.StatusOK, columnRemoval(p, column, nil, answer))
		case answer.Refusal != "":
			shell.Draw(w, r, http.StatusOK, columnForm(p, shown, column, typed, answer))
		case found:
			shell.Draw(w, r, http.StatusOK, shell.PopupClosed(), shell.ContentBeside(p, "columns", columnsList(p, shown, "")), shell.BesidePanel(columnPanel(p, shown, kept)))
		default:
			shell.Draw(w, r, http.StatusOK, shell.PopupClosed(), shell.ContentBeside(p, "columns", columnsList(p, shown, "")), shell.DetailsPanel(true))
		}
	}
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
func (s site) reorderColumns(w http.ResponseWriter, r *http.Request, p shell.Page) {
	columnID, err := uuid.Parse(r.PathValue("id"))
	ofChoices := r.PathValue("id") != ""
	if ofChoices && err != nil {
		http.NotFound(w, r)
		return
	}
	answer, err := s.Shape(r, p, "columns", func(c changes.Change) error {
		if ofChoices {
			return structure.ReorderChoices(c, columnID, shell.PostedIDs(r))
		}
		return structure.ReorderColumns(c, shell.PostedIDs(r))
	})
	shown, readErr := s.columnsOf(r.Context(), p)
	if failure := errors.Join(err, readErr); failure != nil {
		shell.Failed(w, r, failure)
		return
	}
	shell.Draw(w, r, http.StatusOK, columnsList(p, shown, answer.Refusal))
}
