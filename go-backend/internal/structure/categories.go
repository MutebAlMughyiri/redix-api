// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's categories: adding, ordering, renaming and enabling them (UC-012, redix-api #148).

// AddCategory adds the category named name at the end of the change's project's list (FR-39, CategoriesEndpoints.AddCategoryAsync): the one way
// a category is added, by hand or by a project file's load.
func AddCategory(c changes.Change, name string) (store.Category, error) {
	categories, err := c.Q.CategoriesOf(c.Ctx, c.ProjectID)
	if err != nil {
		return store.Category{}, err
	}
	category := store.Category{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, SortOrder: int64(len(categories)), IsActive: true}
	return category, change{c}.saveCategory(store.Category{}, category)
}

// CreateCategory adds the category typed as name at the end of the change's project's list, as addCategory does: invalidName for a name not 1 to
// 100 letters. The rule both doors call, the app's route and the web's New category (redix-api #174).
func CreateCategory(c changes.Change, name string) (store.Category, error) {
	named, ok := naming.Named(name)
	if !ok {
		return store.Category{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return AddCategory(c, named)
}

// ReorderCategories puts the change's project's categories in the order ids gives, as reorderCategories does: the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). invalidOrder (400) for ids that are not exactly the project's categories.
func ReorderCategories(c changes.Change, ids []uuid.UUID) error {
	categories, err := c.Q.CategoriesOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	return reorder(categories, ids, func(row store.Category) uuid.UUID { return row.ID },
		func(row store.Category, place int64) store.Category { row.SortOrder = place; return row }, change{c}.saveCategory)
}

// changeCategory runs apply on categoryID in the change's project: NotFound for one the project does not hold.
func changeCategory(c changes.Change, categoryID uuid.UUID, apply func(*store.Category)) error {
	before, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	after := before
	apply(&after)
	return change{c}.saveCategory(before, after)
}

// RenameCategory names categoryID name, refusing a name the naming rule refuses as invalidName (UC-012): the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). NotFound for a category the project does not hold.
func RenameCategory(c changes.Change, categoryID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return changeCategory(c, categoryID, func(category *store.Category) { category.Name = named })
}

// ActivateCategory disables categoryID, so it and its items leave entry and stay in the reports (BR-15), or brings it back when active: the rule
// both doors call, the app's route and the web's Categories and items (redix-api #174). NotFound for a category the project does not hold.
func ActivateCategory(c changes.Change, categoryID uuid.UUID, active bool) error {
	return changeCategory(c, categoryID, func(category *store.Category) { category.IsActive = active })
}
