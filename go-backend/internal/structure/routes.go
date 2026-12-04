// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
	"github.com/google/uuid"
)

// Routes keeps a project's structure (UC-012, UC-013).
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// write runs work as one change to the project's structure (changes.Writer.Write).
func (s Routes) write(w http.ResponseWriter, r *http.Request, caller access.Caller, work func(changes.Change) error) bool {
	return s.writer.Write(w, r, caller, work)
}

// done runs work as write does and answers 200 with an empty body.
func (s Routes) done(w http.ResponseWriter, r *http.Request, caller access.Caller, work func(changes.Change) error) {
	s.writer.Done(w, r, caller, work)
}

// Map routes the structure: reading it for whoever reads the project, changing it for whoever holds ManageStructure in a project not finished
// (AC-04.1). What is no longer wanted is disabled (BR-15); only a table no entry is in is removed. An item and its
// tables are added and edited in contracts, since a table may be a contract (redix-api #193 R24).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	reads := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ReadProject, handler) }
	manage := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageStructure, handler) }
	const project = "/projects/{projectId:guid}"
	router.Handle("GET", project+"/categories", reads(s.list))
	router.Handle("GET", project+"/categories/offered", reads(s.offered))
	router.Handle("POST", project+"/categories", manage(s.addCategory))
	router.Handle("POST", project+"/categories/reorder", manage(s.reorderLines))
	router.Handle("PUT", project+"/categories/{categoryId:guid}", manage(s.renameCategory))
	router.Handle("POST", project+"/categories/{categoryId:guid}/disable", manage(s.activateCategory(false)))
	router.Handle("POST", project+"/categories/{categoryId:guid}/enable", manage(s.activateCategory(true)))
	router.Handle("DELETE", project+"/categories/{categoryId:guid}", manage(s.deleteCategory))
	router.Handle("POST", project+"/categories/{categoryId:guid}/items/reorder", manage(s.reorderItems))
	router.Handle("PUT", project+"/items/{itemId:guid}", manage(s.renameItem))
	router.Handle("POST", project+"/items/{itemId:guid}/disable", manage(s.activateItem(false)))
	router.Handle("POST", project+"/items/{itemId:guid}/enable", manage(s.activateItem(true)))
	router.Handle("PUT", project+"/items/{itemId:guid}/side", manage(s.changeItemSide))
	router.Handle("PUT", project+"/items/{itemId:guid}/category", manage(s.moveItem))
	router.Handle("POST", project+"/items/{itemId:guid}/tables/{tableId:guid}/own-columns", manage(s.giveOwnColumns))
	router.Handle("PUT", project+"/items/{itemId:guid}/table-percentages", manage(s.setTablePercentages))
	router.Handle("POST", project+"/items/{itemId:guid}/tables/reorder", manage(s.reorderTables))
	router.Handle("GET", project+"/column-sets", reads(s.sets))
	router.Handle("POST", project+"/column-sets", manage(s.addSet))
	router.Handle("PUT", project+"/column-sets/{setId:guid}", manage(s.renameSet))
	router.Handle("DELETE", project+"/column-sets/{setId:guid}", manage(s.deleteSet))
	router.Handle("GET", project+"/column-sets/{setId:guid}/columns", reads(s.columns))
	router.Handle("POST", project+"/column-sets/{setId:guid}/columns", manage(s.addColumn))
	router.Handle("POST", project+"/column-sets/{setId:guid}/columns/list", manage(s.addListColumn))
	router.Handle("POST", project+"/column-sets/{setId:guid}/columns/reorder", manage(s.reorderColumns))
	router.Handle("PUT", project+"/column-sets/{setId:guid}/columns/{columnId:guid}", manage(s.editColumn))
	router.Handle("GET", project+"/lists", reads(s.lists))
	router.Handle("POST", project+"/lists", manage(s.addList))
	router.Handle("PUT", project+"/lists/{listId:guid}", manage(s.renameList))
	router.Handle("DELETE", project+"/lists/{listId:guid}", manage(s.deleteList))
	router.Handle("POST", project+"/lists/{listId:guid}/choices", manage(s.addChoice))
	router.Handle("POST", project+"/lists/{listId:guid}/choices/reorder", manage(s.reorderChoices))
	router.Handle("PUT", project+"/lists/{listId:guid}/choices/{choiceId:guid}", manage(s.editChoice))
}

type reorderRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

// nameRequest is the body that names a category, an item, a column set or a list.
type nameRequest struct {
	Name string `json:"name"`
}

// listRequest is a new list as the app sends it: its name and the choices it starts with, in order, none when left out (R53).
type listRequest struct {
	Name    string   `json:"name"`
	Choices []string `json:"choices,omitzero"`
}

// list is every line and item of the project, disabled ones included.
func (s Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// offered is the active items of itemType in active lines, a line with nothing to offer left out (AC-05.1, AC-05.3, AC-38.1).
func (s Routes) offered(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	kind, err := itemTypes.Parse(r.URL.Query().Get("itemType"))
	if err != nil {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	offering, err := OfferedOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), ItemType(kind))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, offering)
	}
}

// addCategoryRequest is the body POST /projects/{projectId}/categories (UC-012) reads.
type addCategoryRequest struct {
	Name      string `json:"name"`
	IsRevenue bool   `json:"isRevenue"`
}

// addCategory adds a category for expenses or revenue as CreateCategory does: 201 with it.
func (s Routes) addCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addCategoryRequest
	if !web.Read(w, r, &request) {
		return
	}
	var category store.Category
	added := s.write(w, r, caller, func(c changes.Change) (err error) {
		category, err = CreateCategory(c, request.Name, request.IsRevenue)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+category.ProjectID.String()+"/categories/"+category.ID.String())
		web.JSON(w, r, http.StatusCreated, LineView{ID: category.ID, Name: category.Name, IsRevenue: category.IsRevenue, IsActive: true})
	}
}

// deleteCategory removes a category that holds no item: 404 for one the project does not hold, categoryHasItems (409) for one still holding an
// item (redix-api #193 R19).
func (s Routes) deleteCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c changes.Change) error { return DeleteCategory(c, web.ID(r, "categoryId")) })
}

// reorderLines puts the lines of one side, its categories and the items standing alone, in the order given, their order in the summary and the
// periodic report (AC-39.1): invalidOrder (400) for a list that is not exactly the lines of one side.
func (s Routes) reorderLines(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderLines(c, request.IDs) })
	}
}

// renameCategory renames a category, refusing a name the naming rule refuses as invalidName (UC-012), as RenameCategory does.
func (s Routes) renameCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return RenameCategory(c, web.ID(r, "categoryId"), request.Name) })
	}
}

// activateCategory disables a category, so it and its items leave entry and stay in the reports (BR-15), or brings it back, as ActivateCategory does.
func (s Routes) activateCategory(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.done(w, r, caller, func(c changes.Change) error { return ActivateCategory(c, web.ID(r, "categoryId"), active) })
	}
}

// moveItemRequest is the body PUT /projects/{projectId}/items/{itemId}/category (UC-012) reads; no category for an item to stand alone.
type moveItemRequest struct {
	CategoryID uuid.UUID `json:"categoryId,omitzero"`
}

// moveItem moves an item into a category of its side, or out to stand alone (redix-api #193 R19): 404 for an item or a category the project does
// not hold, itemOfOtherSide (409) for a category of the other side.
func (s Routes) moveItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request moveItemRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return MoveItem(c, web.ID(r, "itemId"), request.CategoryID) })
	}
}

// reorderItems puts a category's items in the order given, their order in the periodic report: 404 for a category the project does not hold,
// invalidOrder (400) for a list that is not exactly its items.
func (s Routes) reorderItems(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.done(w, r, caller, func(c changes.Change) error { return ReorderItems(c, web.ID(r, "categoryId"), request.IDs) })
}

// renameItem renames an item, refusing a name the naming rule refuses as invalidName (UC-012), as RenameItem does.
func (s Routes) renameItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return RenameItem(c, web.ID(r, "itemId"), request.Name) })
	}
}

// activateItem disables an item, so it leaves entry and stays in the reports (BR-15), or brings it back, as ActivateItem does.
func (s Routes) activateItem(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.done(w, r, caller, func(c changes.Change) error { return ActivateItem(c, web.ID(r, "itemId"), active) })
	}
}

// tablePercentagesRequest is the body PUT /projects/{projectId}/items/{itemId}/table-percentages (UC-012) reads.
type tablePercentagesRequest struct {
	IsOn bool `json:"isOn"`
}

// setTablePercentages sets whether the item's sheet calculates each table's percentage of the whole (AC-46.9).
func (s Routes) setTablePercentages(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request tablePercentagesRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return SetTablePercentages(c, web.ID(r, "itemId"), request.IsOn) })
	}
}

// sideRequest is the body PUT /projects/{projectId}/items/{itemId}/side (UC-012) reads.
type sideRequest struct {
	Type ItemType `json:"type"`
}

// changeItemSide puts an item on the other side (FR-38, redix-api #193): while no entry is in its tables, or itemHasEntries, and it holds no contract,
// or itemHasContract; and never the other side of the category it is in, itemOfOtherSide.
func (s Routes) changeItemSide(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request sideRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ChangeItemSide(c, web.ID(r, "itemId"), request.Type) })
	}
}

// giveOwnColumns gives a table a copy of its columns under its own name (AC-41.3): 404 for a table the project does not hold.
func (s Routes) giveOwnColumns(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c changes.Change) error { return GiveOwnColumns(c, web.ID(r, "itemId"), web.ID(r, "tableId")) })
}

// reorderTables puts all the item's tables - named and contracts' alike - in the order given, the order of its sheet (AC-46.8):
// invalidOrder (400) for a list that is not exactly them.
func (s Routes) reorderTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderTables(c, web.ID(r, "itemId"), request.IDs) })
	}
}

// sets is the project's column sets, in order, each with how many columns it has and how many tables use it.
func (s Routes) sets(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := SetsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addSet adds a column set with its four fixed columns (redix-api #193 R11, R47, R60): invalidName (400), setNameTaken (409); 201 with its id.
func (s Routes) addSet(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.named(w, r, caller, CreateSet)
}

// named adds what the body names through create and answers 201 with its id.
func (s Routes) named(w http.ResponseWriter, r *http.Request, caller access.Caller, create func(changes.Change, string) (uuid.UUID, error)) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.added(w, r, caller, func(c changes.Change) (uuid.UUID, error) { return create(c, request.Name) })
	}
}

// added answers 201 with the id create adds, as its refusals otherwise say.
func (s Routes) added(w http.ResponseWriter, r *http.Request, caller access.Caller, create func(changes.Change) (uuid.UUID, error)) {
	var id uuid.UUID
	isAdded := s.write(w, r, caller, func(c changes.Change) (err error) {
		id, err = create(c)
		return err
	})
	if isAdded {
		web.JSON(w, r, http.StatusCreated, map[string]uuid.UUID{"id": id})
	}
}

// renameSet names a set: 404 for one the project does not hold, invalidName (400), setNameTaken (409).
func (s Routes) renameSet(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return RenameSet(c, web.ID(r, "setId"), request.Name) })
	}
}

// deleteSet removes a set no table uses: 404 for one the project does not hold, setInUse (409) for one a table uses.
func (s Routes) deleteSet(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c changes.Change) error { return DeleteSet(c, web.ID(r, "setId")) })
}

// columns is a set's columns, in order: 404 for a set the project does not hold.
func (s Routes) columns(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ColumnsIn(r.Context(), s.database.Queries(), web.ID(r, "projectId"), web.ID(r, "setId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addColumn adds a column at the end of a set, asked in every table using it (AC-41.1): 404 for a set the project does not hold; invalidName,
// invalidHolds (400); columnNameTaken and holdsTaken (409).
func (s Routes) addColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ColumnRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return CreateColumn(c, web.ID(r, "setId"), request) })
	}
}

// addListColumn adds a list with its choices, and a column of it named as it, to a set, all of it or nothing (redix-api #193 R53): 404 for a set
// the project does not hold; invalidName (400); listNameTaken, choiceNameTaken and columnNameTaken (409).
func (s Routes) addListColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request listRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return CreateListColumn(c, web.ID(r, "setId"), request.Name, request.Choices)
		})
	}
}

// reorderColumns puts a set's columns in the order given, the fixed ones too (BR-20): invalidOrder (400) for a list that is not exactly
// its columns.
func (s Routes) reorderColumns(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderColumns(c, web.ID(r, "setId"), request.IDs) })
	}
}

// editColumn changes a column's name, and whether it is required and prints; what it holds never changes (BR-20, BR-21): 404 for a column not the
// project's; invalidName (400); columnNameTaken, and fixedColumn for more than a new name on a fixed one (409).
func (s Routes) editColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request EditRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return EditColumn(c, web.ID(r, "setId"), web.ID(r, "columnId"), request)
		})
	}
}

// lists is the project's lists, in order, each with its choices.
func (s Routes) lists(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addList adds a list with its choices, all of it or nothing (redix-api #193 R9, R53): invalidName (400), listNameTaken and choiceNameTaken (409); 201
// with its id.
func (s Routes) addList(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request listRequest
	if web.Read(w, r, &request) {
		s.added(w, r, caller, func(c changes.Change) (uuid.UUID, error) { return CreateList(c, request.Name, request.Choices) })
	}
}

// renameList names a list: 404 for one the project does not hold, invalidName (400), listNameTaken (409).
func (s Routes) renameList(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return RenameList(c, web.ID(r, "listId"), request.Name) })
	}
}

// deleteList removes a list no column offers, with its choices: 404 for one the project does not hold, listInUse (409) for one a column offers.
func (s Routes) deleteList(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c changes.Change) error { return DeleteList(c, web.ID(r, "listId")) })
}

// addChoice adds a choice at the end of a list: 404 for a list the project does not hold; invalidName (400); choiceNameTaken (409).
func (s Routes) addChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return CreateChoice(c, web.ID(r, "listId"), request) })
	}
}

// reorderChoices puts a list's choices in the order given: invalidOrder (400) for a list that is not exactly its choices.
func (s Routes) reorderChoices(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderChoices(c, web.ID(r, "listId"), request.IDs) })
	}
}

// editChoice changes a choice's name and whether a new entry is offered it (D4): 404 for a choice not the project's; invalidName (400); choiceNameTaken
// (409).
func (s Routes) editChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return EditChoice(c, web.ID(r, "listId"), web.ID(r, "choiceId"), request)
		})
	}
}
