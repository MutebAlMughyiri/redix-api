// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"
	"net/http"
	"strings"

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
func (s Routes) write(w http.ResponseWriter, r *http.Request, caller access.Caller, work func(change) error) bool {
	return s.writer.Write(w, r, caller, func(c changes.Change) error { return work(change{c}) })
}

// done runs work as write does and answers 200 with an empty body.
func (s Routes) done(w http.ResponseWriter, r *http.Request, caller access.Caller, work func(change) error) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return work(change{c}) })
}

// Map routes the structure: reading it for whoever reads the project, changing it for whoever holds ManageStructure in a project not finished
// (AC-04.1). What is no longer wanted is disabled (BR-15); only a subgroup no entry uses is removed.
func Map(router *web.Router, gate *access.Gate, database db.DB, clock clock.Clock) {
	s := Routes{database: database, writer: changes.Writer{Database: database, Clock: clock}}
	reads := func(handler access.Handler) http.HandlerFunc { return gate.Needs(access.ReadProject, handler) }
	manage := func(handler access.Handler) http.HandlerFunc { return gate.Changes(access.ManageStructure, handler) }
	const project = "/projects/{projectId:guid}"
	router.Handle("GET", project+"/categories", reads(s.list))
	router.Handle("GET", project+"/categories/offered", reads(s.offered))
	router.Handle("POST", project+"/categories", manage(s.addCategory))
	router.Handle("POST", project+"/categories/reorder", manage(s.reorderCategories))
	router.Handle("PUT", project+"/categories/{categoryId:guid}", manage(s.renameCategory))
	router.Handle("POST", project+"/categories/{categoryId:guid}/disable", manage(s.activateCategory(false)))
	router.Handle("POST", project+"/categories/{categoryId:guid}/enable", manage(s.activateCategory(true)))
	router.Handle("POST", project+"/categories/{categoryId:guid}/items", manage(s.addItem))
	router.Handle("POST", project+"/categories/{categoryId:guid}/items/reorder", manage(s.reorderItems))
	router.Handle("PUT", project+"/items/{itemId:guid}", manage(s.renameItem))
	router.Handle("POST", project+"/items/{itemId:guid}/disable", manage(s.activateItem(false)))
	router.Handle("POST", project+"/items/{itemId:guid}/enable", manage(s.activateItem(true)))
	router.Handle("POST", project+"/items/{itemId:guid}/subgroups", manage(s.addSubgroup))
	router.Handle("PUT", project+"/items/{itemId:guid}/type", manage(s.changeItemType))
	router.Handle("PUT", project+"/items/{itemId:guid}/table-percentages", manage(s.setTablePercentages))
	router.Handle("POST", project+"/items/{itemId:guid}/tables/reorder", manage(s.reorderTables))
	router.Handle("PUT", project+"/items/{itemId:guid}/subgroups/{subgroupId:guid}", manage(s.renameSubgroup))
	router.Handle("DELETE", project+"/items/{itemId:guid}/subgroups/{subgroupId:guid}", manage(s.deleteSubgroup))
	router.Handle("GET", project+"/items/{itemId:guid}/columns", reads(s.columnsOfItem))
	router.Handle("GET", project+"/default-columns/{itemType}", reads(s.columnsOfTemplate))
	router.Handle("POST", project+"/items/{itemId:guid}/columns", manage(s.addToItem))
	router.Handle("POST", project+"/items/{itemId:guid}/columns/reorder", manage(s.reorderOfItem))
	router.Handle("PUT", project+"/items/{itemId:guid}/columns/{columnId:guid}", manage(s.editOfItem))
	router.Handle("DELETE", project+"/items/{itemId:guid}/columns/{columnId:guid}", manage(s.deleteOfItem))
	router.Handle("POST", project+"/default-columns/{itemType}", manage(s.addToTemplate))
	router.Handle("POST", project+"/default-columns/{itemType}/reorder", manage(s.reorderOfTemplate))
	router.Handle("PUT", project+"/default-columns/{itemType}/{columnId:guid}", manage(s.editOfTemplate))
	router.Handle("DELETE", project+"/default-columns/{itemType}/{columnId:guid}", manage(s.deleteOfTemplate))
}

type reorderRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

// nameRequest is the body that names a category, an item or a subgroup.
type nameRequest struct {
	Name string `json:"name"`
}

// list is every category and item of the project, disabled ones included.
func (s Routes) list(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ListOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// offered is what an entry of itemType may choose from: active items of that type in active categories, a category with nothing to offer left out
// (AC-05.1, AC-05.3, AC-38.1).
func (s Routes) offered(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	kind, err := itemTypes.Parse(r.URL.Query().Get("itemType"))
	if err != nil {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	offering, err := OfferedOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"), ItemType(kind))
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, offering)
}

// addCategory adds a category as CreateCategory does: 201 with it.
func (s Routes) addCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if !web.Read(w, r, &request) {
		return
	}
	var category store.Category
	added := s.write(w, r, caller, func(c change) (err error) {
		category, err = CreateCategory(c.Change, request.Name)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+category.ProjectID.String()+"/categories/"+category.ID.String())
		web.JSON(w, r, http.StatusCreated, CategoryView{ID: category.ID, Name: category.Name, IsActive: true})
	}
}

// reorderCategories puts the project's categories in the order given, their order in the periodic report (AC-39.1): invalidOrder (400) for a
// list that is not exactly the project's categories.
func (s Routes) reorderCategories(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.done(w, r, caller, func(c change) error { return ReorderCategories(c.Change, request.IDs) })
}

// renameCategory renames a category, refusing a name the naming rule refuses as invalidName (UC-012), as RenameCategory does.
func (s Routes) renameCategory(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return RenameCategory(c.Change, web.ID(r, "categoryId"), request.Name) })
	}
}

// activateCategory disables a category, so it and its items leave entry and stay in the reports (BR-15), or brings it back, as ActivateCategory does.
func (s Routes) activateCategory(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.done(w, r, caller, func(c change) error { return ActivateCategory(c.Change, web.ID(r, "categoryId"), active) })
	}
}

// addItemRequest is the body POST /projects/{projectId}/categories/{categoryId}/items (UC-012) reads.
type addItemRequest struct {
	Name string   `json:"name"`
	Type ItemType `json:"type"`
}

// addItem adds an item of its type at the end of a category, with its general group and the default columns of its type (FR-05, FR-38): 404 for
// a category the project does not hold, capitalItemExists (409) for a second capital item (BR-31); 201 with it.
func (s Routes) addItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request addItemRequest
	if !web.Read(w, r, &request) {
		return
	}
	var item store.Item
	var general store.Subgroup
	added := s.write(w, r, caller, func(c change) (err error) {
		item, general, err = CreateItem(c.Change, web.ID(r, "categoryId"), request.Name, request.Type)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+web.ID(r, "projectId").String()+"/items/"+item.ID.String())
		web.JSON(w, r, http.StatusCreated, itemViewOf(item, []store.Subgroup{general}))
	}
}

// reorderItems puts a category's items in the order given, their order in the periodic report: 404 for a category the project does not hold,
// invalidOrder (400) for a list that is not exactly its items.
func (s Routes) reorderItems(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.done(w, r, caller, func(c change) error { return ReorderItems(c.Change, web.ID(r, "categoryId"), request.IDs) })
}

// renameItem renames an item, refusing a name the naming rule refuses as invalidName (UC-012), as RenameItem does.
func (s Routes) renameItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return RenameItem(c.Change, web.ID(r, "itemId"), request.Name) })
	}
}

// activateItem disables an item, so it leaves entry and stays in the reports (BR-15), or brings it back, as ActivateItem does.
func (s Routes) activateItem(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.done(w, r, caller, func(c change) error { return ActivateItem(c.Change, web.ID(r, "itemId"), active) })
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
		s.done(w, r, caller, func(c change) error { return SetTablePercentages(c.Change, web.ID(r, "itemId"), request.IsOn) })
	}
}

// addSubgroup adds a named subgroup last among the item's tables (UC-012): 404 for an item the project does not hold, itemTakesNoPurchases (400)
// for an item that takes no purchases, since a sub-table holds purchases (the owner, 7 Nov 2026).
func (s Routes) addSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error {
			_, err := CreateSubgroup(c.Change, web.ID(r, "itemId"), request.Name)
			return err
		})
	}
}

// itemTypeRequest is the body PUT /projects/{projectId}/items/{itemId}/type (UC-012) reads.
type itemTypeRequest struct {
	Type ItemType `json:"type"`
}

// changeItemType changes what an item is for (FR-38): while no entry names it, or itemHasEntries, and no contract, or itemHasContract - though an
// item of purchases or of contractor payments may always become both (the owner, 7 Nov 2026); never an item whose tables are partners,
// itemHasPartners; never a second capital item, capitalItemExists. Its built-in columns become the project's default columns of the new type, and
// the columns a person added stay, after them.
func (s Routes) changeItemType(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request itemTypeRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.done(w, r, caller, func(c change) error { return ChangeItemType(c.Change, web.ID(r, "itemId"), request.Type) })
}

// reorderTables puts all the item's tables - its subgroups, contracts and partners alike - in the order given, the order of its sheet (AC-46.8):
// invalidOrder (400) for a list that is not exactly them.
func (s Routes) reorderTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return ReorderTables(c.Change, web.ID(r, "itemId"), request.IDs) })
	}
}

// renameSubgroup renames a subgroup other than General, refusing a name the naming rule refuses as invalidName (UC-012).
func (s Routes) renameSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error {
			return RenameSubgroup(c.Change, web.ID(r, "itemId"), web.ID(r, "subgroupId"), request.Name)
		})
	}
}

// deleteSubgroup removes a subgroup no entry uses: subgroupInUse (409) for one an entry uses (FR-05).
func (s Routes) deleteSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c change) error { return DeleteSubgroup(c.Change, web.ID(r, "itemId"), web.ID(r, "subgroupId")) })
}

// columnsOfItem is the columns an item asks for, in order; a deleted one is not among them. 404 for an item the project does not hold.
func (s Routes) columnsOfItem(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := ColumnsOfItem(r.Context(), s.database.Queries(), web.ID(r, "projectId"), web.ID(r, "itemId"))
	if errors.Is(err, changes.NotFound) {
		problem.Status(w, r, http.StatusNotFound)
		return
	}
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// columnsOfTemplate is the project's default template for one type of item, in order.
func (s Routes) columnsOfTemplate(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	itemType, ok := itemTypeOf(w, r)
	if !ok {
		return
	}
	views, err := ColumnsOfTemplate(r.Context(), s.database.Queries(), web.ID(r, "projectId"), itemType)
	if err != nil {
		problem.Status(w, r, http.StatusInternalServerError)
		return
	}
	web.JSON(w, r, http.StatusOK, views)
}

// addToItem adds a column to one item, at the end (AC-41.1): invalidName, invalidDataType or invalidOptions (400) for what was typed; 404 for an
// item the project does not hold; revenueTakesNoColumns (400) on a revenue item, which asks only what its template gives it; signedListExists
// (400) for a second list whose choices give a sign (redix-api #129).
func (s Routes) addToItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ColumnRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return AddToItem(c.Change, web.ID(r, "itemId"), request) })
	}
}

// reorderOfItem puts an item's columns in the order given, a core one too (BR-20): invalidOrder (400) for a list that is not exactly its columns.
func (s Routes) reorderOfItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return ReorderItemColumns(c.Change, web.ID(r, "itemId"), request.IDs) })
	}
}

// editOfItem changes a column of one item (BR-20, BR-21): its type never changes, and a list's choices are only added to; signedListExists (400)
// for a sign on a second list of the item (redix-api #129).
func (s Routes) editOfItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request EditRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error {
			return EditItemColumn(c.Change, web.ID(r, "itemId"), web.ID(r, "columnId"), request)
		})
	}
}

// deleteOfItem deletes a column of one item by hiding it: it leaves entry, and its values stay on their entries and in History (AC-41.2, BR-21).
// coreColumn (409) for a core column, which is never deleted (BR-20).
func (s Routes) deleteOfItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c change) error { return DeleteItemColumn(c.Change, web.ID(r, "itemId"), web.ID(r, "columnId")) })
}

// addTemplateColumnRequest is the body POST /projects/{projectId}/default-columns/{itemType} (UC-013) reads.
type addTemplateColumnRequest struct {
	ColumnRequest
	ApplyToAllItems bool `json:"applyToAllItems"`
}

// addToTemplate adds a column to the default template, so new items of this type start with it, and to every existing one with applyToAllItems
// (AC-41.3); refused as on an item.
func (s Routes) addToTemplate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	itemType, ok := itemTypeOf(w, r)
	if !ok {
		return
	}
	var request addTemplateColumnRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error {
			return AddToTemplate(c.Change, itemType, request.ColumnRequest, request.ApplyToAllItems)
		})
	}
}

// reorderTemplateColumnsRequest is the body POST /projects/{projectId}/default-columns/{itemType}/reorder (UC-013) reads.
type reorderTemplateColumnsRequest struct {
	reorderRequest
	ApplyToAllItems bool `json:"applyToAllItems"`
}

// reorderOfTemplate puts the default template in the order given, and with applyToAllItems every existing item of this type follows it, what only
// that item has after the rest (AC-41.3): invalidOrder (400) for a list that is not exactly its columns.
func (s Routes) reorderOfTemplate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	itemType, ok := itemTypeOf(w, r)
	if !ok {
		return
	}
	var request reorderTemplateColumnsRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error { return ReorderTemplate(c.Change, itemType, request.IDs, request.ApplyToAllItems) })
	}
}

// editTemplateColumnRequest is the body PUT /projects/{projectId}/default-columns/{itemType}/{columnId} (UC-013) reads.
type editTemplateColumnRequest struct {
	EditRequest
	ApplyToAllItems bool `json:"applyToAllItems"`
}

// editOfTemplate changes a column of the default template, and with applyToAllItems the same column on every existing item of this type
// (AC-41.3); refused as on an item.
func (s Routes) editOfTemplate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	itemType, ok := itemTypeOf(w, r)
	if !ok {
		return
	}
	var request editTemplateColumnRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c change) error {
			return EditTemplateColumn(c.Change, itemType, web.ID(r, "columnId"), request.EditRequest, request.ApplyToAllItems)
		})
	}
}

// deleteOfTemplate deletes a column of the default template, so new items no longer start with it. With applyToAllItems - sent in the query,
// since a DELETE carries no content (redix-api #98) - it hides it on every existing item of this type too (AC-41.3). coreColumn (409) for a core column.
func (s Routes) deleteOfTemplate(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	itemType, ok := itemTypeOf(w, r)
	if !ok {
		return
	}
	applyToAllItems, given := boolean(r.URL.Query().Get("applyToAllItems"))
	if !given {
		problem.Status(w, r, http.StatusBadRequest)
		return
	}
	s.done(w, r, caller, func(c change) error {
		return DeleteTemplateColumn(c.Change, itemType, web.ID(r, "columnId"), applyToAllItems)
	})
}

// boolean is a query value as bool.TryParse read it: true or false in any case; false and false for anything else or nothing.
func boolean(value string) (bool, bool) {
	value = strings.TrimSpace(value)
	return strings.EqualFold(value, "true"), strings.EqualFold(value, "true") || strings.EqualFold(value, "false")
}
