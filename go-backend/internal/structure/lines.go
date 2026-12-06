// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package structure keeps a project's structure: its main categories and items, each item's tables, the column sets tables point at and the lists
// columns offer (UC-012, UC-013, redix-api #140, #193).
package structure

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/google/uuid"
)

// A project's lines, in the order of its summary: each main category with its items, and each item standing alone (R18, R19, D20). The summary,
// the reports, Add entry, the ticks and the export all read them here.

// Table is a table of an item: its row as kept - a contract's under no name of its own -, the name it shows, its kind, whether it takes entries,
// which a contract stopped does not (redix-api #193 R22), and the columns it ticks, in the project's order (redix-api #196 R3).
type Table struct {
	store.ItemTable
	Title    string
	Kind     TableKind
	IsActive bool
	Columns  []Ticked
}

// TableName is a table as every list names it: its title with its item's name in brackets, as الجلاي (دفعات العظم); one called as its item, its title
// alone (redix-api #193 R30, R38).
func TableName(title, item string) string {
	if title == item {
		return title
	}
	return title + " (" + item + ")"
}

// Item is an item with the main category it is in, uuid.Nil for one standing alone, and its tables in order.
type Item struct {
	store.Item
	CategoryID uuid.UUID
	Tables     []Table
}

// Line is one line of a side of the summary: a main category, or an item standing alone, whose line has its own id and name and holds it alone.
type Line struct {
	ID          uuid.UUID
	Name        string
	IsRevenue   bool
	IsActive    bool
	StandsAlone bool
	SortOrder   int64
	Items       []Item
}

// ItemsOf reads every item of projectID, disabled ones included, in their order. The error is the database's.
func ItemsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Item, error) {
	rows, err := read.ItemsOf(ctx, projectID)
	inCategories, inCategoriesErr := read.ItemCategoriesOf(ctx, projectID)
	tables, tablesErr := read.TablesOf(ctx, projectID)
	columns, columnsErr := ColumnsOf(ctx, read, projectID)
	items := make([]Item, 0, len(rows))
	for _, row := range rows {
		item := Item{Item: row}
		for _, in := range inCategories {
			if in.ItemID == row.ID {
				item.CategoryID = in.CategoryID
			}
		}
		for _, table := range tables {
			if table.ItemTable.ItemID == row.ID {
				item.Tables = append(item.Tables, Table{table.ItemTable, table.Title, TableKind(table.Kind), table.IsActive == 1, ticksOf(columns[table.ItemTable.ID])})
			}
		}
		items = append(items, item)
	}
	return items, errors.Join(err, inCategoriesErr, tablesErr, columnsErr)
}

// ticksOf is the ticks of a table's columns.
func ticksOf(columns []Column) []Ticked {
	ticks := make([]Ticked, 0, len(columns))
	for _, column := range columns {
		ticks = append(ticks, Ticked{ColumnID: column.ID, IsRequired: column.IsRequired})
	}
	return ticks
}

// Lines reads projectID's lines, disabled ones included: those of expenses first, each side in its order, and each category's items in theirs. The
// error is the database's.
func Lines(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Line, error) {
	categories, err := read.CategoriesOf(ctx, projectID)
	items, itemsErr := ItemsOf(ctx, read, projectID)
	var lines []Line
	for _, category := range categories {
		line := Line{ID: category.ID, Name: category.Name, IsRevenue: category.IsRevenue, IsActive: category.IsActive, SortOrder: category.SortOrder}
		for _, item := range items {
			if item.CategoryID == category.ID {
				line.Items = append(line.Items, item)
			}
		}
		lines = append(lines, line)
	}
	for _, item := range items {
		if item.CategoryID == uuid.Nil {
			lines = append(lines, Line{ID: item.ID, Name: item.Name, IsRevenue: ItemType(item.Type).IsRevenue(), IsActive: item.IsActive, StandsAlone: true,
				SortOrder: item.SortOrder, Items: []Item{item}})
		}
	}
	slices.SortStableFunc(lines, func(a, b Line) int {
		if a.IsRevenue != b.IsRevenue && a.IsRevenue {
			return 1
		}
		if a.IsRevenue != b.IsRevenue {
			return -1
		}
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return lines, errors.Join(err, itemsErr)
}

// LineOfItem is the line of lines itemID is in, and the item; found false for an item none holds.
func LineOfItem(lines []Line, itemID uuid.UUID) (line Line, item Item, found bool) {
	for _, line := range lines {
		for _, item := range line.Items {
			if item.ID == itemID {
				return line, item, true
			}
		}
	}
	return Line{}, Item{}, false
}

// CategoryName is the name of the main category itemID of lines is in; "" for one standing alone.
func CategoryName(lines []Line, itemID uuid.UUID) string {
	if line, _, _ := LineOfItem(lines, itemID); !line.StandsAlone {
		return line.Name
	}
	return ""
}

// nextLinePlace is the place after every line of the side isRevenue says, where a new category or an item now standing alone goes.
func nextLinePlace(c changes.Change, isRevenue bool) (int64, error) {
	lines, err := Lines(c.Ctx, c.Q, c.ProjectID)
	lines = slices.DeleteFunc(lines, func(line Line) bool { return line.IsRevenue != isRevenue })
	return nextPlace(lines, func(line Line) int64 { return line.SortOrder }), err
}

// ReorderLines puts the lines of one side of the change's project in the order ids gives, its order in the summary and the periodic report
// (AC-39.1), as reorderLines does: the rule both doors call. invalidOrder (400) for ids that are not exactly the lines of one side.
func ReorderLines(c changes.Change, ids []uuid.UUID) error {
	lines, err := Lines(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(lines, func(line Line) bool { return slices.Contains(ids, line.ID) })
	if at < 0 {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	isRevenue := lines[at].IsRevenue
	lines = slices.DeleteFunc(lines, func(line Line) bool { return line.IsRevenue != isRevenue })
	return reorder(lines, ids, func(line Line) uuid.UUID { return line.ID },
		func(line Line, place int64) Line { line.SortOrder = place; return line }, func(_, line Line) error { return placeLine(c, line) })
}

// placeLine puts line at its place: the category's own, or the item's standing alone.
func placeLine(c changes.Change, line Line) error {
	if line.StandsAlone {
		return changeItem(c, line.ID, func(item *Item) { item.SortOrder = line.SortOrder })
	}
	return changeCategory(c, line.ID, func(category *store.Category) { category.SortOrder = line.SortOrder })
}
