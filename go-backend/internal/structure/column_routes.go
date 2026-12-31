// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// mapColumns routes the project's columns and their choices: listing, adding, ordering and changing them.
func (s Routes) mapColumns(router *web.Router, gate *access.Gate) {
	// Lists the project's columns in their one order, each list column with its choices.
	router.Handle("GET", projectPath+"/columns", gate.Needs(access.ReadProject, s.columns))
	// Adds a column after the project's last, a list column with its choices.
	router.Handle("POST", projectPath+"/columns", gate.Changes(access.AddColumns, s.addColumn))
	// Puts the project's columns in the order given: the order of every table.
	router.Handle("POST", projectPath+"/columns/reorder", gate.Changes(access.EditColumns, s.reorderColumns))
	// Changes a column's name, in every table that ticks it, and whether reports print it; what it holds never changes.
	router.Handle("PUT", projectPath+"/columns/{columnId:guid}", gate.Changes(access.EditColumns, s.editColumn))
	// Adds a choice at the end of a list column.
	router.Handle("POST", projectPath+"/columns/{columnId:guid}/choices", gate.Changes(access.EditColumns, s.addChoice))
	// Puts a list column's choices in the order given.
	router.Handle("POST", projectPath+"/columns/{columnId:guid}/choices/reorder", gate.Changes(access.EditColumns, s.reorderChoices))
	// Changes a choice's name, and whether a new entry is offered it.
	router.Handle("PUT", projectPath+"/columns/{columnId:guid}/choices/{choiceId:guid}", gate.Changes(access.EditColumns, s.editChoice))
}

// columns is the project's columns in their one order, each list column with its choices (redix-api #196 R2, D3, D4).
func (s Routes) columns(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ProjectColumnsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addColumn adds a column last among the project's, a list column with its choices (redix-api #196 R2, D4): invalidName (400); columnNameTaken,
// holdsTaken and choiceNameTaken (409); 201 with its id.
func (s Routes) addColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ColumnRequest
	if web.Read(w, r, &request) {
		s.added(w, r, caller, func(c changes.Change) (uuid.UUID, error) { return AddColumn(c, request) })
	}
}

// added answers 201 with the id create adds, as its refusals otherwise say.
func (s Routes) added(w http.ResponseWriter, r *http.Request, caller access.Caller, create func(changes.Change) (uuid.UUID, error)) {
	var id uuid.UUID
	isAdded := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		id, err = create(c)
		return err
	})
	if isAdded {
		web.JSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
	}
}

// reorderColumns puts the project's columns in the order given, the fixed ones too, the order of every table (redix-api #196 D3): invalidOrder
// (400) for a list that is not exactly its columns.
func (s Routes) reorderColumns(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ReorderColumns(c, request.IDs) })
	}
}

// editColumn changes a column's name, in every table ticking it, and whether reports print it; what it holds never changes (BR-20, BR-21,
// redix-api #196 D5, D6): 404 for a column not the project's; invalidName (400); columnNameTaken, and fixedColumn for a fixed one left out of
// reports (409).
func (s Routes) editColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request EditRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return EditColumn(c, web.ID(r, "columnId"), request) })
	}
}

// addChoice adds a choice at the end of a list column: 404 for a column the project does not hold; invalidName and invalidHolds, for a column not a
// list's (400); choiceNameTaken (409).
func (s Routes) addChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return CreateChoice(c, web.ID(r, "columnId"), request) })
	}
}

// reorderChoices puts a list column's choices in the order given: invalidOrder (400) for a list that is not exactly its choices.
func (s Routes) reorderChoices(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ReorderChoices(c, web.ID(r, "columnId"), request.IDs) })
	}
}

// editChoice changes a choice's name and whether a new entry is offered it (D4): 404 for a choice not the column's; invalidName (400);
// choiceNameTaken (409).
func (s Routes) editChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error {
			return EditChoice(c, web.ID(r, "columnId"), web.ID(r, "choiceId"), request)
		})
	}
}
