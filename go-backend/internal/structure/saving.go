// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
)

// Saving a row of the structure with its History line: the one write path of categories, items, tables, columns and choices (redix-api #148).

func saveCategory(c changes.Change, before, after store.Category) error {
	return c.Save("Categories", after.ID, before.ID == uuid.Nil, categoryFields(before), categoryFields(after),
		func() error { return c.Q.SaveCategory(c.Ctx, store.SaveCategoryParams(after)) })
}

// saveItem saves the item with the category it is in, which is the item's own to History.
func saveItem(c changes.Change, before, after Item) error {
	return c.Save("Items", after.ID, before.ID == uuid.Nil, itemFields(before), itemFields(after), func() error {
		return errors.Join(c.Q.SaveItem(c.Ctx, store.SaveItemParams(after.Item)), placeItem(c, after))
	})
}

// placeItem keeps the category item is in, or that it stands alone.
func placeItem(c changes.Change, item Item) error {
	if item.CategoryID == uuid.Nil {
		return c.Q.RemoveItemCategory(c.Ctx, item.ID)
	}
	return c.Q.SaveItemCategory(c.Ctx, store.SaveItemCategoryParams{ItemID: item.ID, CategoryID: item.CategoryID})
}

// saveTable saves the table's row with the columns it ticks, which are a contract's own to History, but as it is turned into a contract or back.
func saveTable(c changes.Change, before, after Table) error {
	return c.Save([]string{"ItemTables", "Contracts"}[min(before.Kind, after.Kind)], after.ID, before.ID == uuid.Nil, tableFields(before), tableFields(after),
		func() error {
			return errors.Join(c.Q.SaveTable(c.Ctx, store.SaveTableParams(after.ItemTable)), tick(c, before, after), nameCapital(c, after))
		})
}

// nameCapital keeps the capital table a partner's table in «توزيعات الأرباح» is for (redix-api #226 D2), chosen again on its Edit (the owner,
// 26 Dec 2026).
func nameCapital(c changes.Change, table Table) error {
	if table.CapitalTableID == uuid.Nil {
		return nil
	}
	return c.Q.SaveDistributionTable(c.Ctx, store.SaveDistributionTableParams{TableID: table.ID, CapitalTableID: table.CapitalTableID})
}

// tick keeps the columns after ticks, the ones only before ticked taken off.
func tick(c changes.Change, before, after Table) error {
	var err error
	for _, was := range before.Columns {
		if !slices.ContainsFunc(after.Columns, func(tick Ticked) bool { return tick.ColumnID == was.ColumnID }) {
			err = errors.Join(err, c.Q.RemoveTableColumn(c.Ctx, store.RemoveTableColumnParams{TableID: after.ID, ColumnID: was.ColumnID}))
		}
	}
	for _, tick := range after.Columns {
		err = errors.Join(err, c.Q.SaveTableColumn(c.Ctx, store.SaveTableColumnParams{TableID: after.ID, ColumnID: tick.ColumnID, IsRequired: tick.IsRequired}))
	}
	return err
}

func saveColumn(c changes.Change, before, after Column) error {
	return c.Save("ProjectColumns", after.ID, before.ID == uuid.Nil, columnFields(before), columnFields(after), func() error {
		return c.Q.SaveProjectColumn(c.Ctx, store.SaveProjectColumnParams{ID: after.ID, ProjectID: c.ProjectID, Key: after.Key, Name: after.Name,
			Holds: int64(after.Holds), ShowInReports: after.ShowInReports, SortOrder: after.sortOrder})
	})
}

func removeColumn(c changes.Change, column Column) error {
	return c.Remove("ProjectColumns", column.ID, columnFields(column), func() error { return c.Q.RemoveProjectColumn(c.Ctx, column.ID) })
}

func saveChoice(c changes.Change, columnID uuid.UUID, before, after Choice) error {
	return c.Save("ColumnChoices", after.ID, before.ID == uuid.Nil, choiceFields(columnID, before), choiceFields(columnID, after), func() error {
		return c.Q.SaveColumnChoice(c.Ctx, store.SaveColumnChoiceParams{ID: after.ID, ColumnID: columnID, Name: after.Name, SortOrder: after.sortOrder,
			IsOffered: after.IsOffered})
	})
}

func removeChoice(c changes.Change, columnID uuid.UUID, choice Choice) error {
	return c.Remove("ColumnChoices", choice.ID, choiceFields(columnID, choice), func() error { return c.Q.RemoveColumnChoice(c.Ctx, choice.ID) })
}

// The rows as History keeps them, under the names its lines have always used, such as ProjectId, an enum as its number.

func categoryFields(row store.Category) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "SortOrder": row.SortOrder, "IsActive": row.IsActive, "Side": row.Side}
}

func itemFields(row Item) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "CategoryId": row.CategoryID, "Name": row.Name,
		"Side": row.Side, "SortOrder": row.SortOrder, "IsActive": row.IsActive, "BuiltIn": row.BuiltIn}
}

func tableFields(row Table) map[string]any {
	return map[string]any{"ItemId": row.ItemID, "Name": row.Name, "SortOrder": row.SortOrder, "Columns": row.Columns, "CapitalTableId": row.CapitalTableID}
}

func columnFields(row Column) map[string]any {
	return map[string]any{"Key": row.Key, "Name": row.Name, "Holds": int64(row.Holds), "ShowInReports": row.ShowInReports, "SortOrder": row.sortOrder}
}

func choiceFields(columnID uuid.UUID, row Choice) map[string]any {
	return map[string]any{"ColumnId": columnID, "Name": row.Name, "SortOrder": row.sortOrder, "IsOffered": row.IsOffered}
}
