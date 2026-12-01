// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"
	"net/http"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A category's items: adding, ordering, renaming and enabling them, and changing an item's type (UC-012, redix-api #148).

// CreateItem adds the item typed as name of itemType at the end of categoryID, as addItem does: invalidName for a name not 1 to 100 letters, then
// the refusals of AddItem. The rule both doors call, the app's route and the web's Add item (redix-api #174).
func CreateItem(c changes.Change, categoryID uuid.UUID, name string, itemType ItemType) (store.Item, store.Subgroup, error) {
	named, ok := naming.Named(name)
	if !ok {
		return store.Item{}, store.Subgroup{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return AddItem(c, categoryID, named, itemType)
}

// AddItem adds the item named name of its type at the end of the category, with its general group and the default columns of its type (FR-05,
// FR-38, CategoriesEndpoints.AddItemAsync): 404 for a category the project does not hold, capitalItemExists (409) for a second capital item
// (BR-31). The one way an item is added, by hand or by a project file's load.
func AddItem(c changes.Change, categoryID uuid.UUID, name string, itemType ItemType) (store.Item, store.Subgroup, error) {
	one := change{c}
	if _, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID})); err != nil {
		return store.Item{}, store.Subgroup{}, err
	}
	if err := one.refuseASecondCapital(itemType); err != nil {
		return store.Item{}, store.Subgroup{}, err
	}
	items, err := c.Q.ItemsOfCategory(c.Ctx, categoryID)
	if err != nil {
		return store.Item{}, store.Subgroup{}, err
	}
	item := store.Item{ID: uuid.Must(uuid.NewV7()), CategoryID: categoryID, Name: name, Type: int64(itemType), SortOrder: int64(len(items)), IsActive: true}
	general := store.Subgroup{ID: uuid.Must(uuid.NewV7()), ItemID: item.ID, Name: generalName}
	if err := one.saveItem(store.Item{}, item); err != nil {
		return store.Item{}, store.Subgroup{}, err
	}
	if err := one.saveSubgroup(store.Subgroup{}, general); err != nil {
		return store.Item{}, store.Subgroup{}, err
	}
	return item, general, one.addTemplateColumns(item, false)
}

// refuseASecondCapital refuses capitalItemExists when itemType is the capital and the project has its capital item already: one project, one
// capital, so its total is the whole capital every reader sees (BR-31, redix-api #109).
func (c change) refuseASecondCapital(itemType ItemType) error {
	if itemType != Capital {
		return nil
	}
	exists, err := c.Q.CapitalItemExists(c.Ctx, c.ProjectID)
	if err == nil && exists {
		return changes.Refuse(http.StatusConflict, capitalItemExists)
	}
	return err
}

// addTemplateColumns gives item the project's default columns of its type: each at its place in the template for a new item (Item.New), or
// renumbered from the first place when the item's type changes (FR-38).
func (c change) addTemplateColumns(item store.Item, renumbered bool) error {
	defaults, err := c.Q.DefaultColumnsOfType(c.Ctx, store.DefaultColumnsOfTypeParams{ProjectID: c.ProjectID, ItemType: item.Type})
	if err != nil {
		return err
	}
	for i, row := range defaults {
		one := ofDefaultColumn(row)
		if renumbered {
			one.SortOrder = int64(i)
		}
		if err := c.saveItemColumn(store.ItemColumn{}, one.onItem(uuid.Must(uuid.NewV7()), item.ID, false)); err != nil {
			return err
		}
	}
	return nil
}

// ReorderItems puts categoryID's items in the order ids gives, as reorderItems does: the rule both doors call, the app's route and the web's
// Categories and items (redix-api #174). NotFound for a category the project does not hold; invalidOrder (400) for ids that are not exactly its
// items.
func ReorderItems(c changes.Change, categoryID uuid.UUID, ids []uuid.UUID) error {
	if _, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID})); err != nil {
		return err
	}
	items, err := c.Q.ItemsOfCategory(c.Ctx, categoryID)
	if err != nil {
		return err
	}
	return reorder(items, ids, func(row store.Item) uuid.UUID { return row.ID },
		func(row store.Item, place int64) store.Item { row.SortOrder = place; return row }, change{c}.saveItem)
}

// itemIn is itemID in the change's project, or changes.NotFound for one it does not hold (ProjectStructure.ItemOfAsync, BR-33).
func itemIn(c changes.Change, itemID uuid.UUID) (store.Item, error) {
	return changes.Found(c.Q.ItemOf(c.Ctx, store.ItemOfParams{ID: itemID, ProjectID: c.ProjectID}))
}

// changeItem runs apply on itemID in the change's project: NotFound for one the project does not hold.
func changeItem(c changes.Change, itemID uuid.UUID, apply func(*store.Item)) error {
	before, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	after := before
	apply(&after)
	return change{c}.saveItem(before, after)
}

// RenameItem names itemID name, refusing a name the naming rule refuses as invalidName (UC-012): the rule both doors call, the app's route and
// the web's Categories and items (redix-api #174). NotFound for an item the project does not hold.
func RenameItem(c changes.Change, itemID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return changeItem(c, itemID, func(item *store.Item) { item.Name = named })
}

// ActivateItem disables itemID, so it leaves entry and stays in the reports (BR-15), or brings it back when active: the rule both doors call,
// the app's route and the web's Categories and items (redix-api #174). NotFound for an item the project does not hold.
func ActivateItem(c changes.Change, itemID uuid.UUID, active bool) error {
	return changeItem(c, itemID, func(item *store.Item) { item.IsActive = active })
}

// ChangeItemType makes itemID for to, as changeItemType does: the rule both doors call, the app's route and the web's Change type (redix-api
// #174). NotFound for an item the project does not hold, then refuseTypeChange's refusals.
func ChangeItemType(c changes.Change, itemID uuid.UUID, to ItemType) error {
	one := change{c}
	before, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	if err := one.refuseTypeChange(before, to); err != nil {
		return err
	}
	after := before
	after.Type = int64(to)
	if err := one.saveItem(before, after); err != nil {
		return err
	}
	return one.rebuildColumns(after)
}

func (c change) refuseTypeChange(item store.Item, to ItemType) error {
	from := ItemType(item.Type)
	widens := to == Both && (from == Purchases || from == ContractorPayments)
	if !widens {
		holds, err := c.Q.ItemHasEntries(c.Ctx, item.ID)
		if err != nil || holds {
			return errors.Join(err, conflictIf(holds, itemHasEntries))
		}
		contracts, err := c.Q.ContractsOfItem(c.Ctx, item.ID)
		if err != nil || len(contracts) > 0 {
			return errors.Join(err, conflictIf(len(contracts) > 0, itemHasContract))
		}
	}
	partners, err := c.Q.PartnersInItem(c.Ctx, item.ID)
	if err != nil || len(partners) > 0 {
		return errors.Join(err, conflictIf(len(partners) > 0, itemHasPartners))
	}
	if from == to {
		return nil
	}
	return c.refuseASecondCapital(to)
}

// conflictIf is the refusal of code, a conflict with what a row holds, when holds, and no error otherwise.
func conflictIf(holds bool, code string) error {
	if holds {
		return changes.Refuse(http.StatusConflict, code)
	}
	return nil
}

// rebuildColumns gives item the default columns of its type in place of its built-in ones, keeping after them the columns a person added that the
// template does not hold.
func (c change) rebuildColumns(item store.Item) error {
	defaults, err := c.Q.DefaultColumnsOfType(c.Ctx, store.DefaultColumnsOfTypeParams{ProjectID: c.ProjectID, ItemType: item.Type})
	if err != nil {
		return err
	}
	columns, err := c.Q.ColumnsOfItem(c.Ctx, item.ID)
	if err != nil {
		return err
	}
	var kept []store.ItemColumn
	for _, row := range columns {
		inTemplate := false
		for _, template := range defaults {
			inTemplate = inTemplate || template.Key == row.Key
		}
		if ofItemColumn(row).isCustom() && !inTemplate {
			kept = append(kept, row)
			continue
		}
		if err := c.Remove("ItemColumns", row.ID, itemColumnFields(row), func() error { return c.Q.RemoveItemColumn(c.Ctx, row.ID) }); err != nil {
			return err
		}
	}
	if err := c.addTemplateColumns(item, true); err != nil {
		return err
	}
	for place, before := range kept {
		after := before
		after.SortOrder = int64(len(defaults) + place)
		if err := c.saveItemColumn(before, after); err != nil {
			return err
		}
	}
	return nil
}
