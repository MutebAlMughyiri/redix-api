// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
)

// A project's main categories: adding, renaming, enabling and deleting them (UC-012, redix-api #148, #193 R19).

// AddCategory adds the category named name after the lines of its side, expenses or revenue, which never changes (FR-39, D19): the one way a
// category is added, by hand or by a project file's import. partnersEquitySide (400) for the built-in items' side, which holds no category
// (redix-api #226 D0).
func AddCategory(c changes.Change, name string, side Side) (store.Category, error) {
	if side == PartnersEquity {
		return store.Category{}, changes.Refuse(http.StatusBadRequest, partnersEquitySide)
	}
	place, err := nextLinePlace(c, side)
	if err != nil {
		return store.Category{}, err
	}
	category := store.Category{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, SortOrder: place, IsActive: true, Side: int64(side)}
	return category, saveCategory(c, store.Category{}, category)
}

// CreateCategory adds the category typed as name after the lines of its side, as addCategory does: invalidName for a name not 1 to 100 letters.
// The rule both doors call, the app's route and the web's New category (redix-api #174).
func CreateCategory(c changes.Change, name string, side Side) (store.Category, error) {
	named, ok := naming.Named(name)
	if !ok {
		return store.Category{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return AddCategory(c, named, side)
}

// changeCategory runs apply on categoryID in the change's project: NotFound for one the project does not hold.
func changeCategory(c changes.Change, categoryID uuid.UUID, apply func(*store.Category)) error {
	before, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	after := before
	apply(&after)
	return saveCategory(c, before, after)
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

// DeleteCategory removes categoryID while it holds no item, as deleteCategory does: the rule both doors call (R19). NotFound for a category the
// project does not hold; categoryHasItems (409).
func DeleteCategory(c changes.Change, categoryID uuid.UUID) error {
	category, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID}))
	if err != nil {
		return err
	}
	items, err := itemsIn(c, categoryID)
	if err != nil || len(items) > 0 {
		return errors.Join(err, conflictIf(len(items) > 0, categoryHasItems))
	}
	return c.Remove("Categories", categoryID, categoryFields(category), func() error { return c.Q.RemoveCategory(c.Ctx, categoryID) })
}

// itemsIn is the items of categoryID, in order.
func itemsIn(c changes.Change, categoryID uuid.UUID) ([]Item, error) {
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID, c.Language)
	return slices.DeleteFunc(items, func(item Item) bool { return item.CategoryID != categoryID }), err
}
