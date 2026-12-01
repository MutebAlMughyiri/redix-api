// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"math"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// The default columns a new item of each type starts with, the template's, and applying their change to every item (AC-41.3,
// redix-api #148).

// ColumnsOfTemplate is projectID's default template for itemType, in order, as columnsOfTemplate answers it: the rule both doors call, the app's
// route and the web's Columns (redix-api #174). The error is the database's.
func ColumnsOfTemplate(ctx context.Context, read *store.Queries, projectID uuid.UUID, itemType ItemType) ([]ColumnView, error) {
	template, err := read.DefaultColumnsOfType(ctx, store.DefaultColumnsOfTypeParams{ProjectID: projectID, ItemType: int64(itemType)})
	if err != nil {
		return nil, err
	}
	var views []ColumnView
	for _, row := range template {
		views = append(views, ofDefaultColumn(row).view(row.ID))
	}
	return views, nil
}

// template is the route project's default columns of itemType.
func (c change) template(itemType ItemType) ([]store.DefaultColumn, error) {
	return c.Q.DefaultColumnsOfType(c.Ctx, store.DefaultColumnsOfTypeParams{ProjectID: c.ProjectID, ItemType: int64(itemType)})
}

// columnsOfType is the columns of the project's items of itemType, by item.
func (c change) columnsOfType(itemType ItemType) (map[uuid.UUID][]store.ItemColumn, error) {
	items, err := c.Q.ItemsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return nil, err
	}
	columns, err := c.Q.ColumnsOf(c.Ctx, c.ProjectID)
	byItem := map[uuid.UUID][]store.ItemColumn{}
	for _, item := range items {
		if ItemType(item.Type) == itemType {
			byItem[item.ID] = []store.ItemColumn{}
		}
	}
	for _, row := range columns {
		if shown, ofType := byItem[row.ItemID]; ofType {
			byItem[row.ItemID] = append(shown, row)
		}
	}
	return byItem, err
}

// AddToTemplate adds the column typed to the change's project's template of itemType, and to every existing item of that type when applyToAll,
// as addToTemplate does: the rule both doors call, the app's route and the web's New column (redix-api #174). Refused as addToTemplate answers.
func AddToTemplate(c changes.Change, itemType ItemType, typed ColumnRequest, applyToAll bool) error {
	if itemType.IsRevenue() {
		return changes.Refuse(http.StatusBadRequest, revenueTakesNoColumns)
	}
	if refusal := typed.refusalOfNew(); refusal != nil {
		return refusal
	}
	one := change{c}
	template, err := one.template(itemType)
	if err != nil {
		return err
	}
	added := typed.newColumn(int64(len(template)))
	if hasTwoSignedLists(append(asColumns(template, ofDefaultColumn), added)) {
		return changes.Refuse(http.StatusBadRequest, signedListExists)
	}
	if err := one.saveDefaultColumn(store.DefaultColumn{}, added.inTemplate(uuid.Must(uuid.NewV7()), c.ProjectID, int64(itemType))); err != nil {
		return err
	}
	if !applyToAll {
		return nil
	}
	byItem, err := one.columnsOfType(itemType)
	if err != nil {
		return err
	}
	for itemID, columns := range byItem {
		onItem := added
		onItem.SortOrder = int64(len(columns))
		if hasTwoSignedLists(append(asColumns(columns, ofItemColumn), onItem)) {
			return changes.Refuse(http.StatusBadRequest, signedListExists)
		}
		if err := one.saveItemColumn(store.ItemColumn{}, onItem.onItem(uuid.Must(uuid.NewV7()), itemID)); err != nil {
			return err
		}
	}
	return nil
}

// ReorderTemplate puts the change's project's template of itemType in the order ids gives, and every existing item of that type after it when
// applyToAll, what only that item has after the rest, as reorderOfTemplate does: the rule both doors call, the app's route and the web's Columns
// (redix-api #174). invalidOrder (400) for ids that are not exactly the template's columns.
func ReorderTemplate(c changes.Change, itemType ItemType, ids []uuid.UUID, applyToAll bool) error {
	one := change{c}
	template, err := one.template(itemType)
	if err != nil {
		return err
	}
	places, ok := inOrder(idsOf(template, func(row store.DefaultColumn) uuid.UUID { return row.ID }), ids)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	placeOfKey := map[string]int64{}
	for _, before := range template {
		after := before
		after.SortOrder = places[before.ID]
		placeOfKey[before.Key] = after.SortOrder
		if err := one.saveDefaultColumn(before, after); err != nil {
			return err
		}
	}
	if !applyToAll {
		return nil
	}
	byItem, err := one.columnsOfType(itemType)
	if err != nil {
		return err
	}
	for _, columns := range byItem {
		slices.SortStableFunc(columns, func(a, b store.ItemColumn) int {
			if placeA, placeB := placeOr(placeOfKey, a.Key), placeOr(placeOfKey, b.Key); placeA != placeB {
				return compare(placeA, placeB)
			}
			return compare(a.SortOrder, b.SortOrder)
		})
		for place, before := range columns {
			after := before
			after.SortOrder = int64(place)
			if err := one.saveItemColumn(before, after); err != nil {
				return err
			}
		}
	}
	return nil
}

func placeOr(places map[string]int64, key string) int64 {
	if place, found := places[key]; found {
		return place
	}
	return math.MaxInt64
}

func compare(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// templateColumn is columnID of the template of itemType, and the whole template: changes.NotFound for none.
func (c change) templateColumn(itemType ItemType, columnID uuid.UUID) (store.DefaultColumn, []store.DefaultColumn, error) {
	template, err := c.template(itemType)
	if err != nil {
		return store.DefaultColumn{}, nil, err
	}
	at := slices.IndexFunc(template, func(row store.DefaultColumn) bool { return row.ID == columnID })
	if at < 0 {
		return store.DefaultColumn{}, nil, changes.NotFound
	}
	return template[at], template, nil
}

// EditTemplateColumn makes columnID of the template of itemType as typed, and the same column on every existing item of that type when
// applyToAll, as editOfTemplate does: the rule both doors call, the app's route and the web's Edit column (redix-api #174). NotFound for no such
// column; refused as editOfTemplate answers.
func EditTemplateColumn(c changes.Change, itemType ItemType, columnID uuid.UUID, typed EditRequest, applyToAll bool) error {
	one := change{c}
	before, template, err := one.templateColumn(itemType, columnID)
	if err != nil {
		return err
	}
	edited, refusal := ofDefaultColumn(before).edited(typed)
	if refusal != nil {
		return refusal
	}
	after := edited.inTemplate(before.ID, before.ProjectID, before.ItemType)
	edits := asColumns(template, ofDefaultColumn)
	edits[slices.IndexFunc(template, func(row store.DefaultColumn) bool { return row.ID == before.ID })] = edited
	if hasTwoSignedLists(edits) {
		return changes.Refuse(http.StatusBadRequest, signedListExists)
	}
	if err := one.saveDefaultColumn(before, after); err != nil {
		return err
	}
	if !applyToAll {
		return nil
	}
	return one.editOnItems(itemType, before.Key, typed)
}

// editOnItems makes typed of the column key on every shown column of the project's items of itemType; a column its own rules refuse it to stays
// as it is, as Column.Edit left it.
func (c change) editOnItems(itemType ItemType, key string, typed EditRequest) error {
	byItem, err := c.columnsOfType(itemType)
	if err != nil {
		return err
	}
	for _, columns := range byItem {
		var changed []store.ItemColumn
		for i, row := range columns {
			if row.Key != key {
				continue
			}
			if edited, refusal := ofItemColumn(row).edited(typed); refusal == nil {
				columns[i] = edited.onItem(row.ID, row.ItemID)
				changed = append(changed, row)
			}
		}
		if hasTwoSignedLists(asColumns(columns, ofItemColumn)) {
			return changes.Refuse(http.StatusBadRequest, signedListExists)
		}
		for _, before := range changed {
			if err := c.saveItemColumn(before, columns[slices.IndexFunc(columns, func(row store.ItemColumn) bool { return row.ID == before.ID })]); err != nil {
				return err
			}
		}
	}
	return nil
}

// RemoveTemplateColumn removes columnID of the template of itemType and, when applyToAll, the column of its key on every existing item of that
// type (AC-41.3), each with its History line, and is the items' columns removed, whose values entries.DeleteTemplateColumn then takes off their
// entries (redix-api #111 R6). NotFound for no such column; coreColumn (409) for a core one.
func RemoveTemplateColumn(c changes.Change, itemType ItemType, columnID uuid.UUID, applyToAll bool) ([]store.ItemColumn, error) {
	one := change{c}
	column, _, err := one.templateColumn(itemType, columnID)
	if err != nil {
		return nil, err
	}
	if column.IsCore {
		return nil, changes.Refuse(http.StatusConflict, coreColumn)
	}
	if err := one.Remove("DefaultColumns", column.ID, defaultColumnFields(column), func() error { return c.Q.RemoveDefaultColumn(c.Ctx, column.ID) }); err != nil {
		return nil, err
	}
	if !applyToAll {
		return nil, nil
	}
	byItem, err := one.columnsOfType(itemType)
	if err != nil {
		return nil, err
	}
	var removed []store.ItemColumn
	for _, columns := range byItem {
		for _, row := range columns {
			if row.Key == column.Key && !row.IsCore {
				if err := one.removeItemColumn(row); err != nil {
					return nil, err
				}
				removed = append(removed, row)
			}
		}
	}
	return removed, nil
}
