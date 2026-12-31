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

// mapItems routes the project's items: ordering, renaming, disabling, enabling and deleting them, moving them to the other side or another
// category, and ordering their tables.
func (s Routes) mapItems(router *web.Router, gate *access.Gate) {
	// Puts a category's items in the order given, their order in the periodic report.
	router.Handle("POST", projectPath+"/categories/{categoryId:guid}/items/reorder", gate.Changes(access.EditItems, s.reorderItems))
	// Renames an item.
	router.Handle("PUT", projectPath+"/items/{itemId:guid}", gate.Changes(access.EditItems, s.renameItem))
	// Disables an item: it leaves entry, and stays in the reports.
	router.Handle("POST", projectPath+"/items/{itemId:guid}/disable", gate.Changes(access.DisableItems, s.activateItem(false)))
	// Enables a disabled item again.
	router.Handle("POST", projectPath+"/items/{itemId:guid}/enable", gate.Changes(access.DisableItems, s.activateItem(true)))
	// Deletes an item that holds no table; never a built-in item.
	router.Handle("DELETE", projectPath+"/items/{itemId:guid}", gate.Changes(access.DeleteItems, s.deleteItem))
	// Moves an item to the other side, expenses or revenue, while it holds no contract and no entry in its tables; never a built-in item.
	router.Handle("PUT", projectPath+"/items/{itemId:guid}/side", gate.Changes(access.EditItems, s.changeItemSide))
	// Moves an item into a category of its side, or out to stand alone.
	router.Handle("PUT", projectPath+"/items/{itemId:guid}/category", gate.Changes(access.EditItems, s.moveItem))
	// Puts an item's tables, contracts included, in the order given: the order of its sheet.
	router.Handle("POST", projectPath+"/items/{itemId:guid}/tables/reorder", gate.Changes(access.EditTables, s.reorderTables))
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
		s.writer.Done(w, r, caller, func(c changes.Change) error { return MoveItem(c, web.ID(r, "itemId"), request.CategoryID) })
	}
}

// reorderItems puts a category's items in the order given, their order in the periodic report: 404 for a category the project does not hold,
// invalidOrder (400) for a list that is not exactly its items.
func (s Routes) reorderItems(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if !web.Read(w, r, &request) {
		return
	}
	s.writer.Done(w, r, caller, func(c changes.Change) error { return ReorderItems(c, web.ID(r, "categoryId"), request.IDs) })
}

// renameItem renames an item, refusing a name the naming rule refuses as invalidName (UC-012), as RenameItem does.
func (s Routes) renameItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return RenameItem(c, web.ID(r, "itemId"), request.Name) })
	}
}

// activateItem disables an item, so it leaves entry and stays in the reports (BR-15), or brings it back, as ActivateItem does.
func (s Routes) activateItem(active bool) access.Handler {
	return func(w http.ResponseWriter, r *http.Request, caller access.Caller) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ActivateItem(c, web.ID(r, "itemId"), active) })
	}
}

// deleteItem removes an item that holds no table, as DeleteItem does: 404 for one the project does not hold, builtInItem (409) for a built-in item,
// itemHasTables (409) while it holds a table.
func (s Routes) deleteItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.writer.Done(w, r, caller, func(c changes.Change) error { return DeleteItem(c, web.ID(r, "itemId")) })
}

// sideRequest is the body PUT /projects/{projectId}/items/{itemId}/side (UC-012) reads.
type sideRequest struct {
	Side Side `json:"side"`
}

// changeItemSide puts an item on the other side (FR-38, redix-api #193): never a built-in item, builtInItem, nor onto their side, partnersEquitySide;
// while no entry is in its tables, or itemHasEntries, and it holds no contract, or itemHasContract; and never the other side of the category it is in,
// itemOfOtherSide.
func (s Routes) changeItemSide(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request sideRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ChangeItemSide(c, web.ID(r, "itemId"), request.Side) })
	}
}

// reorderTables puts all the item's tables - named and contracts' alike - in the order given, the order of its sheet (AC-46.8), under EditTables
// as the tables are what move (the owner, 27 Dec 2026, findings row 670): invalidOrder (400) for a list that is not exactly them.
func (s Routes) reorderTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.writer.Done(w, r, caller, func(c changes.Change) error { return ReorderTables(c, web.ID(r, "itemId"), request.IDs) })
	}
}
