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

// Map routes the structure: reading it for whoever reads the project, as Add entry's pickers do, and each change for whoever holds its own
// permission (redix-api #208 R3), in a project not finished (AC-04.1). What is no longer wanted is disabled (BR-15); only a table no entry is in
// is removed. An item and its tables are added and edited in contracts, since a table may be a contract (redix-api #193 R24).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	reads := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ReadProject, handler) }
	const project = "/projects/{projectId:guid}"
	// Lists every category and item of the project, disabled ones included.
	router.Handle("GET", project+"/categories", reads(s.list))
	// Lists the active items of one side, itemType, in active categories: those an entry may choose.
	router.Handle("GET", project+"/categories/offered", reads(s.offered))
	// Adds a category for expenses or revenue.
	router.Handle("POST", project+"/categories", gate.Changes(access.AddCategories, s.addCategory))
	// Puts one side's categories, and its items standing alone, in the order given: their order in the summary and the periodic report.
	router.Handle("POST", project+"/categories/reorder", gate.Changes(access.EditCategories, s.reorderLines))
	// Renames a category.
	router.Handle("PUT", project+"/categories/{categoryId:guid}", gate.Changes(access.EditCategories, s.renameCategory))
	// Disables a category: it and its items leave entry, and stay in the reports.
	router.Handle("POST", project+"/categories/{categoryId:guid}/disable", gate.Changes(access.DisableCategories, s.activateCategory(false)))
	// Enables a disabled category again.
	router.Handle("POST", project+"/categories/{categoryId:guid}/enable", gate.Changes(access.DisableCategories, s.activateCategory(true)))
	// Deletes a category that holds no item.
	router.Handle("DELETE", project+"/categories/{categoryId:guid}", gate.Changes(access.DeleteCategories, s.deleteCategory))
	// Puts a category's items in the order given, their order in the periodic report.
	router.Handle("POST", project+"/categories/{categoryId:guid}/items/reorder", gate.Changes(access.EditItems, s.reorderItems))
	// Renames an item.
	router.Handle("PUT", project+"/items/{itemId:guid}", gate.Changes(access.EditItems, s.renameItem))
	// Disables an item: it leaves entry, and stays in the reports.
	router.Handle("POST", project+"/items/{itemId:guid}/disable", gate.Changes(access.DisableItems, s.activateItem(false)))
	// Enables a disabled item again.
	router.Handle("POST", project+"/items/{itemId:guid}/enable", gate.Changes(access.DisableItems, s.activateItem(true)))
	// Moves an item to the other side, expenses or revenue, while it holds no contract and no entry in its tables.
	router.Handle("PUT", project+"/items/{itemId:guid}/side", gate.Changes(access.EditItems, s.changeItemSide))
	// Moves an item into a category of its side, or out to stand alone.
	router.Handle("PUT", project+"/items/{itemId:guid}/category", gate.Changes(access.EditItems, s.moveItem))
	// Sets whether the item's sheet shows each table's share of the item's total.
	router.Handle("PUT", project+"/items/{itemId:guid}/table-percentages", gate.Changes(access.EditItems, s.setTablePercentages))
	// Puts an item's tables, contracts included, in the order given: the order of its sheet.
	router.Handle("POST", project+"/items/{itemId:guid}/tables/reorder", gate.Changes(access.EditItems, s.reorderTables))
	// Lists the project's columns in their one order, each list column with its choices.
	router.Handle("GET", project+"/columns", reads(s.columns))
	// Adds a column after the project's last, a list column with its choices.
	router.Handle("POST", project+"/columns", gate.Changes(access.AddColumns, s.addColumn))
	// Puts the project's columns in the order given: the order of every table.
	router.Handle("POST", project+"/columns/reorder", gate.Changes(access.EditColumns, s.reorderColumns))
	// Changes a column's name, in every table that ticks it, and whether reports print it; what it holds never changes.
	router.Handle("PUT", project+"/columns/{columnId:guid}", gate.Changes(access.EditColumns, s.editColumn))
	// Adds a choice at the end of a list column.
	router.Handle("POST", project+"/columns/{columnId:guid}/choices", gate.Changes(access.EditColumns, s.addChoice))
	// Puts a list column's choices in the order given.
	router.Handle("POST", project+"/columns/{columnId:guid}/choices/reorder", gate.Changes(access.EditColumns, s.reorderChoices))
	// Changes a choice's name, and whether a new entry is offered it.
	router.Handle("PUT", project+"/columns/{columnId:guid}/choices/{choiceId:guid}", gate.Changes(access.EditColumns, s.editChoice))
}

type reorderRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

// nameRequest is the body that names a category or an item.
type nameRequest struct {
	Name string `json:"name"`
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

// reorderTables puts all the item's tables - named and contracts' alike - in the order given, the order of its sheet (AC-46.8):
// invalidOrder (400) for a list that is not exactly them.
func (s Routes) reorderTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderTables(c, web.ID(r, "itemId"), request.IDs) })
	}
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
	isAdded := s.write(w, r, caller, func(c changes.Change) (err error) {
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
		s.done(w, r, caller, func(c changes.Change) error { return ReorderColumns(c, request.IDs) })
	}
}

// editColumn changes a column's name, in every table ticking it, and whether reports print it; what it holds never changes (BR-20, BR-21,
// redix-api #196 D5, D6): 404 for a column not the project's; invalidName (400); columnNameTaken, and fixedColumn for a fixed one left out of
// reports (409).
func (s Routes) editColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request EditRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return EditColumn(c, web.ID(r, "columnId"), request) })
	}
}

// addChoice adds a choice at the end of a list column: 404 for a column the project does not hold; invalidName and invalidHolds, for a column not a
// list's (400); choiceNameTaken (409).
func (s Routes) addChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return CreateChoice(c, web.ID(r, "columnId"), request) })
	}
}

// reorderChoices puts a list column's choices in the order given: invalidOrder (400) for a list that is not exactly its choices.
func (s Routes) reorderChoices(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderChoices(c, web.ID(r, "columnId"), request.IDs) })
	}
}

// editChoice changes a choice's name and whether a new entry is offered it (D4): 404 for a choice not the column's; invalidName (400);
// choiceNameTaken (409).
func (s Routes) editChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return EditChoice(c, web.ID(r, "columnId"), web.ID(r, "choiceId"), request)
		})
	}
}
