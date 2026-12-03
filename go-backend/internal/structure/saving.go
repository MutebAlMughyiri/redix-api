// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"errors"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// Saving a row of the structure with its History line: the one write path of categories, items, tables, sets, columns and lists (redix-api #148).

// change is one write to a project's structure, with the writers of its rows.
type change struct{ changes.Change }

func (c change) saveCategory(before, after store.Category) error {
	return c.Save("Categories", after.ID, before.ID == uuid.Nil, categoryFields(before), categoryFields(after),
		func() error { return c.Q.SaveCategory(c.Ctx, store.SaveCategoryParams(after)) })
}

// saveItem saves the item with the category it is in and the sets it points at, which are the item's own to History.
func (c change) saveItem(before, after Item) error {
	return c.Save("Items", after.ID, before.ID == uuid.Nil, itemFields(before), itemFields(after), func() error {
		err := c.Q.SaveItem(c.Ctx, store.SaveItemParams(after.Item))
		return errors.Join(err, c.placeItem(after), c.pointItem(after.ID, false, after.SetID), c.pointItem(after.ID, true, after.ContractsSetID))
	})
}

// placeItem keeps the category item is in, or that it stands alone.
func (c change) placeItem(item Item) error {
	if item.CategoryID == uuid.Nil {
		return c.Q.RemoveItemCategory(c.Ctx, item.ID)
	}
	return c.Q.SaveItemCategory(c.Ctx, store.SaveItemCategoryParams{ItemID: item.ID, CategoryID: item.CategoryID})
}

// pointItem points itemID at setID, for its contracts or its tables; uuid.Nil at none.
func (c change) pointItem(itemID uuid.UUID, ofContracts bool, setID uuid.UUID) error {
	if setID == uuid.Nil {
		return c.Q.RemoveItemColumnSet(c.Ctx, store.RemoveItemColumnSetParams{ItemID: itemID, IsContracts: ofContracts})
	}
	return c.Q.SaveItemColumnSet(c.Ctx, store.SaveItemColumnSetParams{ItemID: itemID, IsContracts: ofContracts, SetID: setID})
}

func (c change) saveSubgroup(before, after store.Subgroup) error {
	return c.Save("Subgroups", after.ID, before.ID == uuid.Nil, subgroupFields(before), subgroupFields(after),
		func() error { return c.Q.SaveSubgroup(c.Ctx, store.SaveSubgroupParams(after)) })
}

func (c change) saveSet(before, after store.ColumnSet) error {
	return c.Save("ColumnSets", after.ID, before.ID == uuid.Nil, setFields(before), setFields(after),
		func() error { return c.Q.SaveColumnSet(c.Ctx, store.SaveColumnSetParams(after)) })
}

// saveColumn saves the column, a new one with the list it offers.
func (c change) saveColumn(before, after Column) error {
	return c.Save("SetColumns", after.ID, before.ID == uuid.Nil, columnFields(before), columnFields(after), func() error {
		err := c.Q.SaveSetColumn(c.Ctx, store.SaveSetColumnParams{ID: after.ID, SetID: after.setID, Key: after.Key, Name: after.Name, Holds: int64(after.Holds),
			IsRequired: after.IsRequired, ShowInReports: after.ShowInReports, SortOrder: after.sortOrder})
		if err != nil || before.ID != uuid.Nil || after.ListID == uuid.Nil {
			return err
		}
		return c.Q.AddColumnList(c.Ctx, store.AddColumnListParams{ColumnID: after.ID, ListID: after.ListID})
	})
}

func (c change) removeColumn(column Column) error {
	return c.Remove("SetColumns", column.ID, columnFields(column), func() error {
		return errors.Join(c.Q.RemoveColumnList(c.Ctx, column.ID), c.Q.RemoveSetColumn(c.Ctx, column.ID))
	})
}

func (c change) saveList(before, after store.List) error {
	return c.Save("Lists", after.ID, before.ID == uuid.Nil, listFields(before), listFields(after),
		func() error { return c.Q.SaveList(c.Ctx, store.SaveListParams(after)) })
}

func (c change) saveChoice(before, after store.ListChoice) error {
	return c.Save("ListChoices", after.ID, before.ID == uuid.Nil, choiceFields(before), choiceFields(after),
		func() error { return c.Q.SaveListChoice(c.Ctx, store.SaveListChoiceParams(after)) })
}

// The rows as History keeps them, under the C# property names, an enum as its number.

func categoryFields(row store.Category) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "SortOrder": row.SortOrder, "IsActive": row.IsActive, "IsRevenue": row.IsRevenue}
}

func itemFields(row Item) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "CategoryId": row.CategoryID, "SetId": row.SetID, "ContractsSetId": row.ContractsSetID, "Name": row.Name,
		"Type": row.Type, "SortOrder": row.SortOrder, "IsActive": row.IsActive, "ShowsTablePercentages": row.ShowsTablePercentages}
}

func subgroupFields(row store.Subgroup) map[string]any {
	return map[string]any{"ItemId": row.ItemID, "Name": row.Name, "SortOrder": row.SortOrder}
}

func setFields(row store.ColumnSet) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "SortOrder": row.SortOrder}
}

func columnFields(row Column) map[string]any {
	return map[string]any{"SetId": row.setID, "Key": row.Key, "Name": row.Name, "Holds": int64(row.Holds), "IsRequired": row.IsRequired,
		"ShowInReports": row.ShowInReports, "SortOrder": row.sortOrder, "ListId": row.ListID}
}

func listFields(row store.List) map[string]any {
	return map[string]any{"ProjectId": row.ProjectID, "Name": row.Name, "SortOrder": row.SortOrder}
}

func choiceFields(row store.ListChoice) map[string]any {
	return map[string]any{"ListId": row.ListID, "Name": row.Name, "Sign": row.Sign, "SortOrder": row.SortOrder, "IsOffered": row.IsOffered}
}
