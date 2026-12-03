// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's items: adding, ordering, renaming and enabling them, moving them between the main categories, and changing an item's side (UC-012,
// redix-api #148, #193).

// NewItem is a new item: its name, its side, and the main category it goes into, uuid.Nil to stand alone.
type NewItem struct {
	Name       string    `json:"name"`
	Type       ItemType  `json:"type"`
	CategoryID uuid.UUID `json:"categoryId,omitzero"`
}

// AddItem adds the item typed at the end of its category, or after the lines of its side to stand alone, with no table yet (FR-05, FR-38, R18):
// invalidName for a name not 1 to 100 letters, 404 for a category the project does not hold, itemOfOtherSide (409) for a category of the other side.
// Its sheet shows its tables' percentages when showsPercentages (AC-46.9). The one way an item is added, by hand or by a project file's import.
func AddItem(c changes.Change, typed NewItem, showsPercentages bool) (Item, error) {
	named, ok := naming.Named(typed.Name)
	if !ok {
		return Item{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	item, err := placed(c, Item{Item: store.Item{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: named, Type: int64(typed.Type), IsActive: true,
		ShowsTablePercentages: showsPercentages}}, typed.CategoryID)
	if err != nil {
		return Item{}, err
	}
	return item, change{c}.saveItem(Item{}, item)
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
	before, err := ItemIn(c, itemID)
	if err != nil || before.CategoryID == categoryID {
		return err
	}
	after, err := placed(c, before, categoryID)
	if err != nil {
		return err
	}
	return change{c}.saveItem(before, after)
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

// ItemIn is itemID in the change's project, or changes.NotFound for one it does not hold (ProjectStructure.ItemOfAsync, BR-33).
func ItemIn(c changes.Change, itemID uuid.UUID) (Item, error) {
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
	before, err := ItemIn(c, itemID)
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

// ChangeItemSide puts itemID on the side to says, its main category staying when it is of that side (FR-38), as changeItemSide does: the rule both
// doors call, the app's route and the web's Change side (redix-api #174, #193). NotFound for an item the project does not hold; then refuseSideChange's
// refusals; itemOfOtherSide (409) while it is in a category of the other side.
func ChangeItemSide(c changes.Change, itemID uuid.UUID, to ItemType) error {
	before, err := ItemIn(c, itemID)
	if err != nil || ItemType(before.Type) == to {
		return err
	}
	if err := (change{c}).refuseSideChange(before); err != nil {
		return err
	}
	after := before
	after.Type = int64(to)
	if after, err = placed(c, after, before.CategoryID); err != nil {
		return err
	}
	return change{c}.saveItem(before, after)
}

// refuseSideChange refuses to take item off its side: itemHasEntries and itemHasContract (409) for one whose entries or contract are of it.
func (c change) refuseSideChange(item Item) error {
	holds, err := c.Q.ItemHasEntries(c.Ctx, item.ID)
	hasContract := slices.ContainsFunc(item.Tables, func(table Table) bool { return table.Kind == ContractTable })
	return cmp.Or(err, conflictIf(holds, itemHasEntries), conflictIf(hasContract, itemHasContract))
}

// conflictIf is the refusal of code, a conflict with what a row holds, when holds, and no error otherwise.
func conflictIf(holds bool, code string) error {
	if holds {
		return changes.Refuse(http.StatusConflict, code)
	}
	return nil
}
