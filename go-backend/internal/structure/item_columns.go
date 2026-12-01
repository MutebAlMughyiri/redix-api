// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/problem"
	"github.com/google/uuid"
)

// An item's columns: listing, adding, ordering, editing and deleting them (UC-013, redix-api #148).

// The fields an item asks for, changed without a code change (UC-013, FR-41): on one item, or on the project's default template for one type of
// item, which reaches the existing items only when the change says applyToAllItems (BR-21).

// visible is the item's columns but those deleted, which are hidden.
func visible(columns []store.ItemColumn) []store.ItemColumn {
	var shown []store.ItemColumn
	for _, row := range columns {
		if !row.IsHidden {
			shown = append(shown, row)
		}
	}
	return shown
}

func asColumns[T any](rows []T, of func(T) column) []column {
	var columns []column
	for _, row := range rows {
		columns = append(columns, of(row))
	}
	return columns
}

// ColumnsOfItem is the columns itemID of projectID asks for, in order, a deleted one not among them, as columnsOfItem answers them: the rule
// both doors call, the app's route and the web's Columns (redix-api #174). changes.NotFound for an item the project does not hold; any other
// error is the database's.
func ColumnsOfItem(ctx context.Context, read *store.Queries, projectID, itemID uuid.UUID) ([]ColumnView, error) {
	item, err := changes.Found(read.ItemOf(ctx, store.ItemOfParams{ID: itemID, ProjectID: projectID}))
	if err != nil {
		return nil, err
	}
	columns, err := read.ColumnsOfItem(ctx, item.ID)
	if err != nil {
		return nil, err
	}
	var views []ColumnView
	for _, row := range visible(columns) {
		views = append(views, ColumnOf(row))
	}
	return views, nil
}

// itemTypeOf is the route's item type, or false once it has answered 400 for a name or number that is none (ItemTypeInUrl).
func itemTypeOf(w http.ResponseWriter, r *http.Request) (ItemType, bool) {
	value, err := itemTypes.Parse(r.PathValue("itemType"))
	if err != nil {
		problem.Status(w, r, http.StatusBadRequest)
	}
	return ItemType(value), err == nil
}

// AddToItem adds the column typed to itemID, at the end, as addToItem does: the rule both doors call, the app's route and the web's New column
// (redix-api #174). Refused as addToItem answers.
func AddToItem(c changes.Change, itemID uuid.UUID, typed ColumnRequest) error {
	if refusal := typed.refusalOfNew(); refusal != nil {
		return refusal
	}
	one := change{c}
	item, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	if ItemType(item.Type).IsRevenue() {
		return changes.Refuse(http.StatusBadRequest, revenueTakesNoColumns)
	}
	columns, err := c.Q.ColumnsOfItem(c.Ctx, item.ID)
	if err != nil {
		return err
	}
	added := typed.newColumn(int64(len(columns)))
	if hasTwoSignedLists(append(asColumns(visible(columns), ofItemColumn), added)) {
		return changes.Refuse(http.StatusBadRequest, signedListExists)
	}
	return one.saveItemColumn(store.ItemColumn{}, added.onItem(uuid.Must(uuid.NewV7()), item.ID, false))
}

// ReorderItemColumns puts itemID's columns in the order ids gives, a core one too (BR-20), as reorderOfItem does: the rule both doors call, the
// app's route and the web's Columns (redix-api #174). NotFound for an item the project does not hold; invalidOrder (400) for ids that are not
// exactly its columns.
func ReorderItemColumns(c changes.Change, itemID uuid.UUID, ids []uuid.UUID) error {
	one := change{c}
	item, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	columns, err := c.Q.ColumnsOfItem(c.Ctx, item.ID)
	if err != nil {
		return err
	}
	shown := visible(columns)
	places, ok := inOrder(idsOf(shown, func(row store.ItemColumn) uuid.UUID { return row.ID }), ids)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	for _, before := range shown {
		after := before
		after.SortOrder = places[before.ID]
		if err := one.saveItemColumn(before, after); err != nil {
			return err
		}
	}
	return nil
}

// itemColumn is columnID of itemID, and the item's shown columns: changes.NotFound for a column deleted or not the project's.
func itemColumn(c changes.Change, itemID, columnID uuid.UUID) (store.ItemColumn, []store.ItemColumn, error) {
	columns, err := c.Q.ColumnsOfItem(c.Ctx, itemID)
	if err != nil {
		return store.ItemColumn{}, nil, err
	}
	shown := visible(columns)
	at := slices.IndexFunc(shown, func(row store.ItemColumn) bool { return row.ID == columnID })
	if at < 0 {
		return store.ItemColumn{}, nil, changes.NotFound
	}
	if _, err := itemIn(c, itemID); err != nil {
		return store.ItemColumn{}, nil, err
	}
	return shown[at], shown, nil
}

// EditItemColumn makes columnID of itemID as typed, as editOfItem does: the rule both doors call, the app's route and the web's Edit column
// (redix-api #174). NotFound for a column deleted or not the project's; refused as editOfItem answers.
func EditItemColumn(c changes.Change, itemID, columnID uuid.UUID, typed EditRequest) error {
	before, shown, err := itemColumn(c, itemID, columnID)
	if err != nil {
		return err
	}
	edited, refusal := ofItemColumn(before).edited(typed)
	if refusal != nil {
		return refusal
	}
	after := edited.onItem(before.ID, before.ItemID, false)
	if hasTwoSignedLists(asColumns(replaced(shown, after), ofItemColumn)) {
		return changes.Refuse(http.StatusBadRequest, signedListExists)
	}
	return change{c}.saveItemColumn(before, after)
}

// replaced is columns with row in place of the one of its id.
func replaced(columns []store.ItemColumn, row store.ItemColumn) []store.ItemColumn {
	kept := slices.Clone(columns)
	for i := range kept {
		if kept[i].ID == row.ID {
			kept[i] = row
		}
	}
	return kept
}

// DeleteItemColumn deletes columnID of itemID by hiding it, as deleteOfItem does: the rule both doors call, the app's route and the web's Delete
// column (redix-api #174). NotFound for a column deleted or not the project's; coreColumn (409) for a core one.
func DeleteItemColumn(c changes.Change, itemID, columnID uuid.UUID) error {
	before, _, err := itemColumn(c, itemID, columnID)
	if err != nil {
		return err
	}
	return change{c}.hide(before)
}

// hide deletes an item's column by hiding it (ItemColumn.Hide): coreColumn for a core one.
func (c change) hide(before store.ItemColumn) error {
	if before.IsCore {
		return changes.Refuse(http.StatusConflict, coreColumn)
	}
	after := before
	after.IsHidden = true
	return c.saveItemColumn(before, after)
}
