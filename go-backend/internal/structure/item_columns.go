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

func asColumns[T any](rows []T, of func(T) column) []column {
	var columns []column
	for _, row := range rows {
		columns = append(columns, of(row))
	}
	return columns
}

// ColumnsOfItem is the columns itemID of projectID asks for, in order, as columnsOfItem answers them: the rule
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
	for _, row := range columns {
		views = append(views, ColumnOf(row))
	}
	return views, nil
}

// ItemTypeOf is the route's item type, or false once it has answered 400 for a name or number that is none (ItemTypeInUrl).
func ItemTypeOf(w http.ResponseWriter, r *http.Request) (ItemType, bool) {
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
	if hasTwoSignedLists(append(asColumns(columns, ofItemColumn), added)) {
		return changes.Refuse(http.StatusBadRequest, signedListExists)
	}
	return one.saveItemColumn(store.ItemColumn{}, added.onItem(uuid.Must(uuid.NewV7()), item.ID))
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
	places, ok := inOrder(idsOf(columns, func(row store.ItemColumn) uuid.UUID { return row.ID }), ids)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	for _, before := range columns {
		after := before
		after.SortOrder = places[before.ID]
		if err := one.saveItemColumn(before, after); err != nil {
			return err
		}
	}
	return nil
}

// itemColumn is columnID of itemID, and the item's columns: changes.NotFound for a column not the project's.
func itemColumn(c changes.Change, itemID, columnID uuid.UUID) (store.ItemColumn, []store.ItemColumn, error) {
	columns, err := c.Q.ColumnsOfItem(c.Ctx, itemID)
	if err != nil {
		return store.ItemColumn{}, nil, err
	}
	at := slices.IndexFunc(columns, func(row store.ItemColumn) bool { return row.ID == columnID })
	if at < 0 {
		return store.ItemColumn{}, nil, changes.NotFound
	}
	if _, err := itemIn(c, itemID); err != nil {
		return store.ItemColumn{}, nil, err
	}
	return columns[at], columns, nil
}

// EditItemColumn makes columnID of itemID as typed, as editOfItem does: the rule both doors call, the app's route and the web's Edit column
// (redix-api #174). NotFound for a column not the project's; refused as editOfItem answers.
func EditItemColumn(c changes.Change, itemID, columnID uuid.UUID, typed EditRequest) error {
	before, shown, err := itemColumn(c, itemID, columnID)
	if err != nil {
		return err
	}
	edited, refusal := ofItemColumn(before).edited(typed)
	if refusal != nil {
		return refusal
	}
	after := edited.onItem(before.ID, before.ItemID)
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

// ItemColumnOf is columnID of itemID: changes.NotFound for a column not the project's.
func ItemColumnOf(c changes.Change, itemID, columnID uuid.UUID) (store.ItemColumn, error) {
	column, _, err := itemColumn(c, itemID, columnID)
	return column, err
}

// RemoveItemColumn removes columnID of itemID from the structure with its History line, and is the column removed, whose values
// entries.DeleteItemColumn then takes off the item's entries (redix-api #111 R6). NotFound for a column not the project's; coreColumn (409) for a
// core one (BR-20).
func RemoveItemColumn(c changes.Change, itemID, columnID uuid.UUID) (store.ItemColumn, error) {
	column, _, err := itemColumn(c, itemID, columnID)
	if err != nil {
		return store.ItemColumn{}, err
	}
	return column, change{c}.removeItemColumn(column)
}

// removeItemColumn removes an item's column with its History line: coreColumn for a core one.
func (c change) removeItemColumn(column store.ItemColumn) error {
	if column.IsCore {
		return changes.Refuse(http.StatusConflict, coreColumn)
	}
	return c.Remove("ItemColumns", column.ID, itemColumnFields(column), func() error { return c.Q.RemoveItemColumn(c.Ctx, column.ID) })
}
