// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"encoding/json"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// Saving a row of the structure with its History line: the one write path of categories, items, tables and columns (redix-api #148).

// change is one write to a project's structure, with the writers of its rows.
type change struct{ changes.Change }

func (c change) saveCategory(before, after store.Category) error {
	return c.Save("Categories", after.ID, before.ID == uuid.Nil, categoryFields(before), categoryFields(after),
		func() error { return c.Q.SaveCategory(c.Ctx, store.SaveCategoryParams(after)) })
}

func (c change) saveItem(before, after store.Item) error {
	return c.Save("Items", after.ID, before.ID == uuid.Nil, itemFields(before), itemFields(after),
		func() error { return c.Q.SaveItem(c.Ctx, store.SaveItemParams(after)) })
}

func (c change) saveSubgroup(before, after store.Subgroup) error {
	return c.Save("Subgroups", after.ID, before.ID == uuid.Nil, subgroupFields(before), subgroupFields(after),
		func() error { return c.Q.SaveSubgroup(c.Ctx, store.SaveSubgroupParams(after)) })
}

func (c change) saveItemColumn(before, after store.ItemColumn) error {
	return c.Save("ItemColumns", after.ID, before.ID == uuid.Nil, itemColumnFields(before), itemColumnFields(after),
		func() error { return c.Q.SaveItemColumn(c.Ctx, store.SaveItemColumnParams(after)) })
}

func (c change) saveDefaultColumn(before, after store.DefaultColumn) error {
	return c.Save("DefaultColumns", after.ID, before.ID == uuid.Nil, defaultColumnFields(before), defaultColumnFields(after),
		func() error { return c.Q.SaveDefaultColumn(c.Ctx, store.SaveDefaultColumnParams(after)) })
}

// The rows as History keeps them, under the C# property names, an enum as its number.

func categoryFields(row store.Category) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "SortOrder": row.SortOrder, "IsActive": row.IsActive}
}

func itemFields(row store.Item) map[string]any {
	return map[string]any{"CategoryId": row.CategoryID, "Name": row.Name, "Type": row.Type, "SortOrder": row.SortOrder, "IsActive": row.IsActive,
		"ShowsTablePercentages": row.ShowsTablePercentages}
}

func subgroupFields(row store.Subgroup) map[string]any {
	return map[string]any{"ItemId": row.ItemID, "Name": row.Name, "SortOrder": row.SortOrder}
}

func itemColumnFields(row store.ItemColumn) map[string]any {
	return map[string]any{"ItemId": row.ItemID, "IsHidden": row.IsHidden, "Key": row.Key, "Name": row.Name, "DataType": row.DataType, "IsCore": row.IsCore,
		"IsRequired": row.IsRequired, "ShowInReports": row.ShowInReports, "SortOrder": row.SortOrder, "Choices": json.RawMessage(orEmptyList(row.Choices))}
}

func defaultColumnFields(row store.DefaultColumn) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "ItemType": row.ItemType, "Key": row.Key, "Name": row.Name, "DataType": row.DataType,
		"IsCore": row.IsCore, "IsRequired": row.IsRequired, "ShowInReports": row.ShowInReports, "SortOrder": row.SortOrder,
		"Choices": json.RawMessage(orEmptyList(row.Choices))}
}

// orEmptyList is a kept list of choices, or an empty one for a row not yet written.
func orEmptyList(kept string) string {
	if kept == "" {
		return "[]"
	}
	return kept
}
