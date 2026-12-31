// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

// Package structure keeps a project's structure: its main categories and items, each item's tables, and the project's
// columns its tables tick (UC-012, UC-013, redix-api #140, #193, #196). Its fixed words, a line's side, which item is built in, a
// table's kind and what a column holds, are each a type of its own, written and read by name (R11 of redix-api #111, redix-api #148).
package structure

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
)

// A project's lines, in the order of its summary: each main category with its items, and each item standing alone (R18, R19, D20). The summary,
// the reports, Add entry, the ticks and the export all read them here.

// Table is a table of an item: its row as kept - a contract's under no name of its own -, the name it shows, its kind, whether it takes entries,
// which a contract stopped does not (redix-api #193 R22), the columns it ticks, in the project's order (redix-api #196 R3), and for a partner's
// table in «توزيعات الأرباح» the capital table it is for, uuid.Nil for every other (redix-api #226 D2).
type Table struct {
	store.ItemTable
	Title          string
	Kind           TableKind
	IsActive       bool
	Columns        []Ticked
	CapitalTableID uuid.UUID
}

// TableName is a table as every list names it: its title with its item's name in brackets, as Contractor A (دفعات العظم); one called as its item, its title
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

// IsBuiltIn says whether the item is one of those built into every project, which never changes but by its tables (redix-api #226 G2, #229 G12).
func (i Item) IsBuiltIn() bool { return BuiltIn(i.BuiltIn) != NotBuiltIn }

// Line is one line of a side of the summary: a main category, or an item standing alone, whose line has its own id and name and holds it alone.
type Line struct {
	ID          uuid.UUID
	Name        string
	Side        Side
	IsActive    bool
	StandsAlone bool
	SortOrder   int64
	Items       []Item
}

// ItemsOf reads every item of projectID, disabled ones included, in their order, each built-in one named in language (namedIn). The error is the
// database's.
func ItemsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID, language string) ([]Item, error) {
	rows, err := read.ItemsOf(ctx, projectID)
	inCategories, inCategoriesErr := read.ItemCategoriesOf(ctx, projectID)
	tables, tablesErr := read.TablesOf(ctx, projectID)
	distributions, distributionsErr := read.DistributionTablesOf(ctx, projectID)
	columns, columnsErr := ColumnsOf(ctx, read, projectID)
	capitalOf := map[uuid.UUID]uuid.UUID{}
	for _, row := range distributions {
		capitalOf[row.TableID] = row.CapitalTableID
	}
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
				item.Tables = append(item.Tables, Table{table.ItemTable, table.Title, TableKind(table.Kind), table.IsActive == 1, ticksOf(columns[table.ItemTable.ID]),
					capitalOf[table.ItemTable.ID]})
			}
		}
		items = append(items, item)
	}
	namedErr := namedIn(ctx, read, items, language)
	return items, errors.Join(err, inCategoriesErr, tablesErr, distributionsErr, columnsErr, namedErr)
}

// namedIn names each built-in item of items by its word in language, as its reader reads it in every list, an entry's table among them: Partner A
// (Capital) in English (findings row 660). For "", no reader, every item keeps the name it was made with, as a report prints it in Arabic
// (redix-api #226 D0) and a project file names it.
func namedIn(ctx context.Context, read *store.Queries, items []Item, language string) error {
	if language == "" {
		return nil
	}
	words, err := read.ItemWordsIn(ctx, language)
	for i, item := range items {
		for _, word := range words {
			if item.IsBuiltIn() && word.Key == BuiltIn(item.BuiltIn).Word() {
				items[i].Name = word.Value
			}
		}
	}
	return err
}

// ticksOf is the ticks of a table's columns.
func ticksOf(columns []Column) []Ticked {
	ticks := make([]Ticked, 0, len(columns))
	for _, column := range columns {
		ticks = append(ticks, Ticked{ColumnID: column.ID, IsRequired: column.IsRequired})
	}
	return ticks
}

// Lines reads projectID's lines, disabled ones included: those of expenses first, then revenue's, then the partners' equity's two built-in items,
// each side in its order, and each category's items in theirs. The error is the database's.
func Lines(ctx context.Context, read *store.Queries, projectID uuid.UUID, language string) ([]Line, error) {
	categories, err := read.CategoriesOf(ctx, projectID)
	items, itemsErr := ItemsOf(ctx, read, projectID, language)
	var lines []Line
	for _, category := range categories {
		line := Line{ID: category.ID, Name: category.Name, Side: Side(category.Side), IsActive: category.IsActive, SortOrder: category.SortOrder}
		for _, item := range items {
			if item.CategoryID == category.ID {
				line.Items = append(line.Items, item)
			}
		}
		lines = append(lines, line)
	}
	for _, item := range items {
		if item.CategoryID == uuid.Nil {
			lines = append(lines, Line{ID: item.ID, Name: item.Name, Side: Side(item.Side), IsActive: item.IsActive, StandsAlone: true, SortOrder: item.SortOrder,
				Items: []Item{item}})
		}
	}
	slices.SortStableFunc(lines, func(a, b Line) int {
		return cmp.Or(cmp.Compare(a.Side, b.Side), cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.ID.String(), b.ID.String()))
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

// nextLinePlace is the place after every line of side, where a new category or an item now standing alone goes.
func nextLinePlace(c changes.Change, side Side) (int64, error) {
	lines, err := Lines(c.Ctx, c.Q, c.ProjectID, c.Language)
	lines = slices.DeleteFunc(lines, func(line Line) bool { return line.Side != side })
	return nextPlace(lines, func(line Line) int64 { return line.SortOrder }), err
}

// ReorderLines puts the lines of one side of the change's project in the order ids gives, its order in the summary and the periodic report
// (AC-39.1), as reorderLines does: the rule both doors call. invalidOrder (400) for ids that are not exactly the lines of one side.
func ReorderLines(c changes.Change, ids []uuid.UUID) error {
	lines, err := Lines(c.Ctx, c.Q, c.ProjectID, c.Language)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(lines, func(line Line) bool { return slices.Contains(ids, line.ID) })
	if at < 0 {
		return changes.Refuse(http.StatusBadRequest, invalidOrder)
	}
	side := lines[at].Side
	lines = slices.DeleteFunc(lines, func(line Line) bool { return line.Side != side })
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
