// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's items: adding, ordering, renaming and enabling them, moving them between the main categories, and changing an item's type (UC-012,
// redix-api #148, #193).

// NewItem is a new item as the app sends it: its name, its type, which says its side, the main category it goes into, uuid.Nil to stand alone, and
// the sets it points at, each when its type needs it.
type NewItem struct {
	Name           string    `json:"name"`
	Type           ItemType  `json:"type"`
	CategoryID     uuid.UUID `json:"categoryId,omitzero"`
	SetID          uuid.UUID `json:"setId,omitzero"`
	ContractsSetID uuid.UUID `json:"contractsSetId,omitzero"`
}

// CreateItem adds the item typed, as addItem does: invalidName for a name not 1 to 100 letters, then the refusals of AddItem. The rule both doors
// call, the app's route and the web's Add item (redix-api #174).
func CreateItem(c changes.Change, typed NewItem) (Item, store.Subgroup, error) {
	named, ok := naming.Named(typed.Name)
	if !ok {
		return Item{}, store.Subgroup{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	typed.Name = named
	return AddItem(c, typed, false)
}

// AddItem adds the item typed at the end of its category, or after the lines of its side to stand alone, with its general group (FR-05, FR-38,
// R18): 404 for a category or a set the project does not hold, itemOfOtherSide (409) for a category of the other side, capitalItemExists (409) for
// a second capital item (BR-31). Its sheet shows its tables' percentages when showsPercentages (AC-46.9). The one way an item is added, by hand, by
// a project file's import or with a new project.
func AddItem(c changes.Change, typed NewItem, showsPercentages bool) (Item, store.Subgroup, error) {
	if err := (change{c}).refuseASecondCapital(typed.Type); err != nil {
		return Item{}, store.Subgroup{}, err
	}
	item := Item{Item: store.Item{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: typed.Name, Type: int64(typed.Type), IsActive: true,
		ShowsTablePercentages: showsPercentages},
		SetID: typed.SetID, ContractsSetID: typed.ContractsSetID}
	item, err := withSetsOf(c, item)
	if err != nil {
		return Item{}, store.Subgroup{}, err
	}
	if item, err = placed(c, item, typed.CategoryID); err != nil {
		return Item{}, store.Subgroup{}, err
	}
	general := store.Subgroup{ID: uuid.Must(uuid.NewV7()), ItemID: item.ID, Name: generalName}
	return item, general, errors.Join(change{c}.saveItem(Item{}, item), change{c}.saveSubgroup(store.Subgroup{}, general))
}

// placed is item at the end of categoryID, or standing alone after the lines of its side for uuid.Nil: NotFound for a category the project does not
// hold; itemOfOtherSide (409) for one of the other side (D19).
func placed(c changes.Change, item Item, categoryID uuid.UUID) (Item, error) {
	isRevenue := ItemType(item.Type).IsRevenue()
	item.CategoryID = categoryID
	if categoryID == uuid.Nil {
		place, err := nextLinePlace(c, isRevenue)
		item.SortOrder = place
		return item, err
	}
	category, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID}))
	if err != nil {
		return item, err
	}
	if category.IsRevenue != isRevenue {
		return item, changes.Refuse(http.StatusConflict, itemOfOtherSide)
	}
	items, err := itemsIn(c, categoryID)
	item.SortOrder = nextPlace(items, func(one Item) int64 { return one.SortOrder })
	return item, err
}

// MoveItem moves itemID into categoryID, or out to stand alone for uuid.Nil, at its end, as moveItem does: the rule both doors call (R19). An item
// already there stays in its place. NotFound and itemOfOtherSide as placed says.
func MoveItem(c changes.Change, itemID, categoryID uuid.UUID) error {
	before, err := itemIn(c, itemID)
	if err != nil || before.CategoryID == categoryID {
		return err
	}
	after, err := placed(c, before, categoryID)
	if err != nil {
		return err
	}
	return change{c}.saveItem(before, after)
}

// refuseASecondCapital refuses capitalItemExists when itemType is the capital and the project has its capital item already: one project, one
// capital, so its total is the whole capital every reader sees (BR-31, redix-api #109).
func (c change) refuseASecondCapital(itemType ItemType) error {
	if itemType != Capital {
		return nil
	}
	existing, err := CapitalItemOf(c.Ctx, c.Q, c.ProjectID)
	return errors.Join(err, conflictIf(existing != uuid.Nil, capitalItemExists))
}

// ReorderItems puts categoryID's items in the order ids gives, as reorderItems does: the rule both doors call, the app's route and the web's
// Categories and items (redix-api #174). NotFound for a category the project does not hold; invalidOrder (400) for ids that are not exactly its
// items.
func ReorderItems(c changes.Change, categoryID uuid.UUID, ids []uuid.UUID) error {
	if _, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID})); err != nil {
		return err
	}
	items, err := itemsIn(c, categoryID)
	if err != nil {
		return err
	}
	return reorder(items, ids, func(item Item) uuid.UUID { return item.ID },
		func(item Item, place int64) Item { item.SortOrder = place; return item }, change{c}.saveItem)
}

// itemIn is itemID in the change's project, or changes.NotFound for one it does not hold (ProjectStructure.ItemOfAsync, BR-33).
func itemIn(c changes.Change, itemID uuid.UUID) (Item, error) {
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return Item{}, err
	}
	at := slices.IndexFunc(items, func(item Item) bool { return item.ID == itemID })
	if at < 0 {
		return Item{}, changes.NotFound
	}
	return items[at], nil
}

// changeItem runs apply on itemID in the change's project: NotFound for one the project does not hold.
func changeItem(c changes.Change, itemID uuid.UUID, apply func(*Item)) error {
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
	return changeItem(c, itemID, func(item *Item) { item.Name = named })
}

// ActivateItem disables itemID, so it leaves entry and stays in the reports (BR-15), or brings it back when active: the rule both doors call,
// the app's route and the web's Categories and items (redix-api #174). NotFound for an item the project does not hold.
func ActivateItem(c changes.Change, itemID uuid.UUID, active bool) error {
	return changeItem(c, itemID, func(item *Item) { item.IsActive = active })
}

// NewType is what an item becomes: its type, and the sets a type that needs one the item has not chooses, each uuid.Nil to keep the item's own.
type NewType struct {
	Type           ItemType  `json:"type"`
	SetID          uuid.UUID `json:"setId,omitzero"`
	ContractsSetID uuid.UUID `json:"contractsSetId,omitzero"`
}

// ChangeItemType makes itemID for typed.Type, keeping the sets it points at and taking those typed for the rest (FR-38, T13), as changeItemType
// does: the rule both doors call, the app's route and the web's Change type (redix-api #174). NotFound for an item the project does not hold, or a
// set its type needs and neither holds; then refuseTypeChange's refusals; itemOfOtherSide (409) while it is in a category of the other side.
func ChangeItemType(c changes.Change, itemID uuid.UUID, typed NewType) error {
	before, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	if err := (change{c}).refuseTypeChange(before, typed.Type); err != nil {
		return err
	}
	after := before
	after.Type, after.SetID, after.ContractsSetID = int64(typed.Type), cmp.Or(before.SetID, typed.SetID), cmp.Or(before.ContractsSetID, typed.ContractsSetID)
	if after, err = withSetsOf(c, after); err != nil {
		return err
	}
	if typed.Type.IsRevenue() != ItemType(before.Type).IsRevenue() {
		if after, err = placed(c, after, before.CategoryID); err != nil {
			return err
		}
	}
	return change{c}.saveItem(before, after)
}

func (c change) refuseTypeChange(item Item, to ItemType) error {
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
