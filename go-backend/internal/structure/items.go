// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
)

// A project's items: adding, ordering, renaming and enabling them, moving them between the main categories, and changing an item's side (UC-012,
// redix-api #148, #193); and the two built into every project (redix-api #226).

// NewItem is a new item: its name, its side, and the main category it goes into, uuid.Nil to stand alone.
type NewItem struct {
	Name       string    `json:"name"`
	Side       Side      `json:"side"`
	CategoryID uuid.UUID `json:"categoryId,omitzero"`
}

// AddItem adds the item typed at the end of its category, or after the lines of its side to stand alone, with no table yet (FR-05, FR-38, R18):
// invalidName for a name not 1 to 100 letters, then refused as placed says. The one way an item is added, by hand or by a project file's import.
func AddItem(c changes.Change, typed NewItem) (Item, error) {
	named, ok := naming.Named(typed.Name)
	if !ok {
		return Item{}, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	item, err := placed(c, Item{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: named, Side: int64(typed.Side), IsActive: true}, typed.CategoryID)
	if err != nil {
		return Item{}, err
	}
	return item, saveItem(c, Item{}, item)
}

// AddBuiltIns gives the change's project, approved this moment, its built-in items, each on its side with no table yet and named by its Arabic
// word, as every report prints it: «رأس المال» and «توزيعات الأرباح» standing alone on the partners' side (redix-api #226 D0), and «المبيعات» on
// the revenue's (#229 D1). What an approved project starts with, beside its columns.
func AddBuiltIns(c changes.Change) error {
	for place, builtIn := range BuiltIns {
		name, err := c.Q.ArabicWord(c.Ctx, builtIn.Word())
		if err != nil {
			return err
		}
		item := Item{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, Side: int64(builtIn.Side()), SortOrder: int64(place), IsActive: true,
			BuiltIn: int64(builtIn)}
		if err := saveItem(c, Item{}, item); err != nil {
			return err
		}
	}
	return nil
}

// placed is item at the end of categoryID, or standing alone after the lines of its side for uuid.Nil: partnersEquitySide (400) for the built-in
// items' side, which takes none of the owner's (redix-api #226 D0); NotFound for a category the project does not hold; itemOfOtherSide (409) for one
// of the other side (D19).
func placed(c changes.Change, item Item, categoryID uuid.UUID) (Item, error) {
	side := Side(item.Side)
	if side == PartnersEquity {
		return item, changes.Refuse(http.StatusBadRequest, partnersEquitySide)
	}
	item.CategoryID = categoryID
	if categoryID == uuid.Nil {
		place, err := nextLinePlace(c, side)
		item.SortOrder = place
		return item, err
	}
	category, err := changes.Found(c.Q.CategoryOf(c.Ctx, store.CategoryOfParams{ID: categoryID, ProjectID: c.ProjectID}))
	if err != nil {
		return item, err
	}
	if Side(category.Side) != side {
		return item, changes.Refuse(http.StatusConflict, itemOfOtherSide)
	}
	items, err := itemsIn(c, categoryID)
	item.SortOrder = nextPlace(items, func(one Item) int64 { return one.SortOrder })
	return item, err
}

// MoveItem moves itemID into categoryID, or out to stand alone for uuid.Nil, at its end, as moveItem does: the rule both doors call (R19). An item
// already there stays in its place. Refused as changeable and placed say.
func MoveItem(c changes.Change, itemID, categoryID uuid.UUID) error {
	before, err := changeable(c, itemID)
	if err != nil || before.CategoryID == categoryID {
		return err
	}
	after, err := placed(c, before, categoryID)
	if err != nil {
		return err
	}
	return saveItem(c, before, after)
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
		func(item Item, place int64) Item { item.SortOrder = place; return item },
		func(before, after Item) error { return saveItem(c, before, after) })
}

// ItemIn is itemID in the change's project, or changes.NotFound for one it does not hold (BR-33).
func ItemIn(c changes.Change, itemID uuid.UUID) (Item, error) {
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID, c.Language)
	if err != nil {
		return Item{}, err
	}
	at := slices.IndexFunc(items, func(item Item) bool { return item.ID == itemID })
	if at < 0 {
		return Item{}, changes.NotFound
	}
	return items[at], nil
}

// changeable is itemID in the change's project, to be changed: NotFound for one the project does not hold; builtInItem (409) for one built into every
// project, never renamed, moved, disabled or put on another side (redix-api #226 G2).
func changeable(c changes.Change, itemID uuid.UUID) (Item, error) {
	item, err := ItemIn(c, itemID)
	if err == nil && item.IsBuiltIn() {
		return item, changes.Refuse(http.StatusConflict, builtInItem)
	}
	return item, err
}

// changeItem runs apply on itemID in the change's project, refused as changeable says.
func changeItem(c changes.Change, itemID uuid.UUID, apply func(*Item)) error {
	before, err := changeable(c, itemID)
	if err != nil {
		return err
	}
	after := before
	apply(&after)
	return saveItem(c, before, after)
}

// RenameItem names itemID name, refusing a name the naming rule refuses as invalidName (UC-012): the rule both doors call, the app's route and
// the web's Categories and items (redix-api #174). Refused as changeable says.
func RenameItem(c changes.Change, itemID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	return changeItem(c, itemID, func(item *Item) { item.Name = named })
}

// ActivateItem disables itemID, so it leaves entry and stays in the reports (BR-15), or brings it back when active: the rule both doors call,
// the app's route and the web's Categories and items (redix-api #174). Refused as changeable says.
func ActivateItem(c changes.Change, itemID uuid.UUID, active bool) error {
	return changeItem(c, itemID, func(item *Item) { item.IsActive = active })
}

// DeleteItem removes itemID while it holds no table, so no entry, contract or partner's table loses its item (the owner, 26 Dec 2026), as
// deleteItem does: the rule both doors call, the app's route and the web's Categories and items. Refused as changeable says, a built-in item never
// deleted (redix-api #226 G2), then itemHasTables (409) while it holds a table, which is deleted first.
func DeleteItem(c changes.Change, itemID uuid.UUID) error {
	item, err := changeable(c, itemID)
	if err != nil {
		return err
	}
	if len(item.Tables) > 0 {
		return changes.Refuse(http.StatusConflict, itemHasTables)
	}
	return c.Remove("Items", itemID, itemFields(item), func() error {
		if err := c.Q.RemoveItemCategory(c.Ctx, itemID); err != nil {
			return err
		}
		return c.Q.RemoveItem(c.Ctx, itemID)
	})
}

// ChangeItemSide puts itemID on the side to says, its main category staying when it is of that side (FR-38), as changeItemSide does: the rule both
// doors call, the app's route and the web's Change side (redix-api #174, #193). Refused as changeable says, then refuseSideChange's refusals, then
// placed's, itemOfOtherSide (409) while it is in a category of the other side.
func ChangeItemSide(c changes.Change, itemID uuid.UUID, to Side) error {
	before, err := changeable(c, itemID)
	if err != nil || Side(before.Side) == to {
		return err
	}
	if err := refuseSideChange(c, before); err != nil {
		return err
	}
	after := before
	after.Side = int64(to)
	if after, err = placed(c, after, before.CategoryID); err != nil {
		return err
	}
	return saveItem(c, before, after)
}

// refuseSideChange refuses to take item off its side: itemHasEntries and itemHasContract (409) for one whose entries or contract are of it.
func refuseSideChange(c changes.Change, item Item) error {
	holds, err := c.Q.ItemHasEntries(c.Ctx, item.ID)
	hasContract := slices.ContainsFunc(item.Tables, func(table Table) bool { return table.Kind == ContractTable })
	return cmp.Or(err, conflictIf(holds, itemHasEntries), conflictIf(hasContract, itemHasContract))
}

// badRequestIf is the refusal of code, a request that cannot be, when refused, and no error otherwise.
func badRequestIf(refused bool, code string) error {
	if refused {
		return changes.Refuse(http.StatusBadRequest, code)
	}
	return nil
}

// conflictIf is the refusal of code, a conflict with what a row holds, when holds, and no error otherwise.
func conflictIf(holds bool, code string) error {
	if holds {
		return changes.Refuse(http.StatusConflict, code)
	}
	return nil
}
