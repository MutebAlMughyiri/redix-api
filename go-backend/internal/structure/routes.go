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
// (AC-04.1). What is no longer wanted is disabled (BR-15); only a subgroup no entry uses is removed.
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
	router.Handle("POST", project+"/items", manage(s.addItem))
	router.Handle("PUT", project+"/items/{itemId:guid}", manage(s.renameItem))
	router.Handle("POST", project+"/items/{itemId:guid}/disable", manage(s.activateItem(false)))
	router.Handle("POST", project+"/items/{itemId:guid}/enable", manage(s.activateItem(true)))
	router.Handle("POST", project+"/items/{itemId:guid}/subgroups", manage(s.addSubgroup))
	router.Handle("PUT", project+"/items/{itemId:guid}/type", manage(s.changeItemType))
	router.Handle("PUT", project+"/items/{itemId:guid}/category", manage(s.moveItem))
	router.Handle("PUT", project+"/items/{itemId:guid}/column-sets", manage(s.chooseSets))
	router.Handle("POST", project+"/items/{itemId:guid}/own-columns", manage(s.giveOwnColumns))
	router.Handle("PUT", project+"/items/{itemId:guid}/table-percentages", manage(s.setTablePercentages))
	router.Handle("POST", project+"/items/{itemId:guid}/tables/reorder", manage(s.reorderTables))
	router.Handle("PUT", project+"/items/{itemId:guid}/subgroups/{subgroupId:guid}", manage(s.renameSubgroup))
	router.Handle("DELETE", project+"/items/{itemId:guid}/subgroups/{subgroupId:guid}", manage(s.deleteSubgroup))
	router.Handle("GET", project+"/column-sets", reads(s.sets))
	router.Handle("POST", project+"/column-sets", manage(s.addSet))
	router.Handle("PUT", project+"/column-sets/{setId:guid}", manage(s.renameSet))
	router.Handle("DELETE", project+"/column-sets/{setId:guid}", manage(s.deleteSet))
	router.Handle("GET", project+"/column-sets/{setId:guid}/columns", reads(s.columns))
	router.Handle("POST", project+"/column-sets/{setId:guid}/columns", manage(s.addColumn))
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

// nameRequest is the body that names a category, an item or a subgroup.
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

// offered is what an entry of itemType may choose from: active items of that type in active categories, a category with nothing to offer left out
// (AC-05.1, AC-05.3, AC-38.1).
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

// addItem adds an item of its type, in a category of its side or standing alone, with its general group and pointing at its sets (FR-05, FR-38,
// redix-api #193 R18): 404 for a category or a set the project does not hold, itemOfOtherSide (409) for a category of the other side,
// capitalItemExists (409) for a second capital item (BR-31); 201 with it.
func (s Routes) addItem(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewItem
	if !web.Read(w, r, &request) {
		return
	}
	var item Item
	var general store.Subgroup
	added := s.write(w, r, caller, func(c changes.Change) (err error) {
		item, general, err = CreateItem(c, request)
		return err
	})
	if added {
		w.Header().Set("Location", "/projects/"+web.ID(r, "projectId").String()+"/items/"+item.ID.String())
		web.JSON(w, r, http.StatusCreated, itemViewOf(item, []store.Subgroup{general}))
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

// chooseSetsRequest is the body PUT /projects/{projectId}/items/{itemId}/column-sets (UC-013) reads.
type chooseSetsRequest struct {
	SetID          uuid.UUID `json:"setId,omitzero"`
	ContractsSetID uuid.UUID `json:"contractsSetId,omitzero"`
}

// chooseSets points an item at the sets it asks its tables and its contracts with (redix-api #193 R11): 404 for an item, or a set its type needs,
// that the project does not hold.
func (s Routes) chooseSets(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request chooseSetsRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return ChooseSets(c, web.ID(r, "itemId"), request.SetID, request.ContractsSetID)
		})
	}
}

// ownColumnsRequest is the body POST /projects/{projectId}/items/{itemId}/own-columns (UC-013) reads.
type ownColumnsRequest struct {
	OfContracts bool `json:"ofContracts,omitzero"`
}

// giveOwnColumns gives an item a copy of the set it points at under its own name (AC-41.3): 404 for an item the project does not hold, or one that
// points at no such set.
func (s Routes) giveOwnColumns(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ownColumnsRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return GiveOwnColumns(c, web.ID(r, "itemId"), request.OfContracts) })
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

// addSubgroup adds a named subgroup last among the item's tables (UC-012): 404 for an item the project does not hold, itemTakesNoPurchases (400)
// for an item that takes no purchases, since a sub-table holds purchases (the owner, 7 Nov 2026).
func (s Routes) addSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			_, err := CreateSubgroup(c, web.ID(r, "itemId"), request.Name)
			return err
		})
	}
}

// changeItemType changes what an item is for (FR-38): while no entry names it, or itemHasEntries, and no contract, or itemHasContract - though an
// item of purchases or of contractor payments may always become both (the owner, 7 Nov 2026); never an item whose tables are partners,
// itemHasPartners; never a second capital item, capitalItemExists; and never the other side of the category it is in, itemOfOtherSide. It keeps its
// sets, and takes those given for what its new type needs: 404 for a set needed and not given.
func (s Routes) changeItemType(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request NewType
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ChangeItemType(c, web.ID(r, "itemId"), request) })
	}
}

// reorderTables puts all the item's tables - its subgroups, contracts and partners alike - in the order given, the order of its sheet (AC-46.8):
// invalidOrder (400) for a list that is not exactly them.
func (s Routes) reorderTables(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderTables(c, web.ID(r, "itemId"), request.IDs) })
	}
}

// renameSubgroup renames a subgroup other than General, refusing a name the naming rule refuses as invalidName (UC-012).
func (s Routes) renameSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request nameRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return RenameSubgroup(c, web.ID(r, "itemId"), web.ID(r, "subgroupId"), request.Name)
		})
	}
}

// deleteSubgroup removes a subgroup no entry uses: subgroupInUse (409) for one an entry uses (FR-05).
func (s Routes) deleteSubgroup(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.done(w, r, caller, func(c changes.Change) error { return DeleteSubgroup(c, web.ID(r, "itemId"), web.ID(r, "subgroupId")) })
}

// sets is the project's column sets, in order, each with how many columns it has and how many items use it.
func (s Routes) sets(w http.ResponseWriter, r *http.Request, _ access.Caller) {
	views, err := SetsOf(r.Context(), s.database.Queries(), web.ID(r, "projectId"))
	if !changes.Answered(w, r, err) {
		web.JSON(w, r, http.StatusOK, views)
	}
}

// addSet adds a column set with its date and its amount (redix-api #193 R11): invalidName (400), setNameTaken (409); 201 with its id.
func (s Routes) addSet(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.named(w, r, caller, CreateSet)
}

// named adds what the body names through create and answers 201 with its id.
func (s Routes) named(w http.ResponseWriter, r *http.Request, caller access.Caller, create func(changes.Change, string) (uuid.UUID, error)) {
	var request nameRequest
	if !web.Read(w, r, &request) {
		return
	}
	var id uuid.UUID
	added := s.write(w, r, caller, func(c changes.Change) (err error) {
		id, err = create(c, request.Name)
		return err
	})
	if added {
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

// deleteSet removes a set no item uses: 404 for one the project does not hold, setInUse (409) for one an item uses.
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

// addColumn adds a column at the end of a set, asked in every item using it (AC-41.1): 404 for a set the project does not hold; invalidName,
// invalidHolds and signedListExists (400); columnNameTaken and holdsTaken (409).
func (s Routes) addColumn(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ColumnRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return CreateColumn(c, web.ID(r, "setId"), request) })
	}
}

// reorderColumns puts a set's columns in the order given, the date and the amount too (BR-20): invalidOrder (400) for a list that is not exactly
// its columns.
func (s Routes) reorderColumns(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request reorderRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error { return ReorderColumns(c, web.ID(r, "setId"), request.IDs) })
	}
}

// editColumn changes a column's name, and whether it is required and prints; what it holds never changes (BR-20, BR-21): 404 for a column not the
// project's; invalidName (400); columnNameTaken, and fixedColumn for more than a new name on the date or the amount (409).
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

// addList adds a list, with no choices yet (redix-api #193 R9): invalidName (400), listNameTaken (409); 201 with its id.
func (s Routes) addList(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	s.named(w, r, caller, CreateList)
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

// addChoice adds a choice at the end of a list: 404 for a list the project does not hold; invalidName, and signedListExists over the name of a set
// that would hold two signed lists (400); choiceNameTaken (409).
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

// editChoice changes a choice's name, its sign and whether a new entry is offered it (D4): 404 for a choice not the project's; invalidName, and
// signedListExists over the name of a set that would hold two signed lists (400); choiceNameTaken (409).
func (s Routes) editChoice(w http.ResponseWriter, r *http.Request, caller access.Caller) {
	var request ChoiceRequest
	if web.Read(w, r, &request) {
		s.done(w, r, caller, func(c changes.Change) error {
			return EditChoice(c, web.ID(r, "listId"), web.ID(r, "choiceId"), request)
		})
	}
}
