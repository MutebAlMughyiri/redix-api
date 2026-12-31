// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/access"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/clock"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/web"
)

// Routes keeps a project's structure (UC-012, UC-013).
type Routes struct {
	database db.DB
	writer   changes.Writer
}

// Map routes the structure: reading it for whoever reads the project, as Add entry's pickers do, and each change for whoever holds its own
// permission (redix-api #208 R3), in a project not finished (AC-04.1). What is no longer wanted is disabled (BR-15); only a table no entry is in
// is removed. An item and its tables are added and edited in contracts, since a table may be a contract (redix-api #193 R24).
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	s.mapCategories(router, gate)
	s.mapItems(router, gate)
	s.mapColumns(router, gate)
}

// projectPath is where every route of the structure starts: the project's own.
const projectPath = "/projects/{projectId:guid}"

// mapCategories routes the project's categories: listing them and the items an entry may choose, adding, ordering, renaming, disabling,
// enabling and deleting them.
func (s Routes) mapCategories(router *web.Router, gate *access.Gate) {
	// Lists every category and item of the project, disabled ones included.
	router.Handle("GET", projectPath+"/categories", gate.Needs(access.ReadProject, s.list))
	// Lists the active items of one side, in active categories: those an entry may choose.
	router.Handle("GET", projectPath+"/categories/offered", gate.Needs(access.ReadProject, s.offered))
	// Adds a category for expenses or revenue.
	router.Handle("POST", projectPath+"/categories", gate.Changes(access.AddCategories, s.addCategory))
	// Puts one side's categories, and its items standing alone, in the order given: their order in the summary and the periodic report.
	router.Handle("POST", projectPath+"/categories/reorder", gate.Changes(access.EditCategories, s.reorderLines))
	// Renames a category.
	router.Handle("PUT", projectPath+"/categories/{categoryId:guid}", gate.Changes(access.EditCategories, s.renameCategory))
	// Disables a category: it and its items leave entry, and stay in the reports.
	router.Handle("POST", projectPath+"/categories/{categoryId:guid}/disable", gate.Changes(access.DisableCategories, s.activateCategory(false)))
	// Enables a disabled category again.
	router.Handle("POST", projectPath+"/categories/{categoryId:guid}/enable", gate.Changes(access.DisableCategories, s.activateCategory(true)))
	// Deletes a category that holds no item.
	router.Handle("DELETE", projectPath+"/categories/{categoryId:guid}", gate.Changes(access.DeleteCategories, s.deleteCategory))
}

type reorderRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

// nameRequest is the body that names a category or an item.
type nameRequest struct {
	Name string `json:"name"`
}

// list is every line and item of the project, disabled ones included.
func (s Routes) list(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), caller.Language)
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// offered is the active items of side in active lines, a line with nothing to offer left out (AC-05.1, AC-05.3, AC-38.1).
func (s Routes) offered(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	side, isSide := SideNamed(r.URL.Query().Get("side"))
	if !isSide {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	offering, err := OfferedOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), side)
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, offering)
	}
}

// addCategoryRequest is the body POST /projects/{projectId}/categories (UC-012) reads.
type addCategoryRequest struct {
	Name string `json:"name"`
	Side Side   `json:"side"`
}

// addCategory adds a category for expenses or revenue as CreateCategory does: 201 with it; partnersEquitySide (400) for the built-in items' side.
func (s Routes) addCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addCategoryRequest
	if !web.Read(w, r, &request) {
		return
	}
	var category store.Category
	added := s.writer.Write(w, r, caller, func(c changes.Change) (err error) {
		category, err = CreateCategory(c, request.Name, request.Side)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+category.ProjectID.String()+"/categories/"+category.ID.String())
		web.JSON(w, r, http.StatusCreated, LineView{ID: category.ID, Name: category.Name, Side: Side(category.Side), IsActive: true})
	}
}

// deleteCategory removes a category that holds no item: 404 for one the project does not hold, categoryHasItems (409) for one still holding an
// item (redix-api #193 R19).
func (s Routes) deleteCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteCategory(c, web.ID(r, "categoryId")) })
}

// reorderLines puts the lines of one side, its categories and the items standing alone, in the order given, their order in the summary and the
// periodic report (AC-39.1): invalidOrder (400) for a list that is not exactly the lines of one side.
func (s Routes) reorderLines(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ReorderLines(c, request.IDs) })
	}
}

// renameCategory renames a category, refusing a name the naming rule refuses as invalidName (UC-012), as RenameCategory does.
func (s Routes) renameCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return RenameCategory(c, web.ID(r, "categoryId"), request.Name) })
	}
}

// activateCategory disables a category, so it and its items leave entry and stay in the reports (BR-15), or brings it back, as ActivateCategory does.
func (s Routes) activateCategory(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ActivateCategory(c, web.ID(r, "categoryId"), active) })
	}
}
