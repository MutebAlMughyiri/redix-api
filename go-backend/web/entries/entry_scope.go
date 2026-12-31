// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package entries

import (
	"net/url"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/entries"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// EntryScope is the tables a report page's «إضافة قيد» keeps Add entry to (redix-api #228, the owner 28 Dec 2026): its side's, but a built-in
// item's, which its own page keeps (#229 G14); its item's; or the one table it shows, carried in the query and the form as scope.side, scope.item and scope.table. A scope naming none keeps every table, as
// the home's and Entries' Add entry does.
type EntryScope struct {
	// Sides is the side it keeps, none for a scope naming none.
	Sides       []structure.Side
	Item, Table uuid.UUID
}

// holds says whether the scope keeps the table of item: an item's scope that item's, the one table it names or any; a side's the side's items
// but the built-in ones.
func (s EntryScope) holds(item entries.OfferedItem, table entries.OfferedTable) bool {
	if s.Item != uuid.Nil {
		return s.Item == item.ID && (s.Table == uuid.Nil || s.Table == table.ID)
	}
	return len(s.Sides) == 0 || (slices.Contains(s.Sides, item.Side) && item.BuiltIn == structure.NotBuiltIn)
}

// within is lines holding only the tables the scope keeps, an item or a line left with none taken out.
func (s EntryScope) within(lines []entries.OfferedLine) []entries.OfferedLine {
	var kept []entries.OfferedLine
	for _, line := range lines {
		var items []entries.OfferedItem
		for _, item := range line.Items {
			item.Tables = slices.DeleteFunc(slices.Clone(item.Tables), func(table entries.OfferedTable) bool { return !s.holds(item, table) })
			if len(item.Tables) > 0 {
				items = append(items, item)
			}
		}
		if line.Items = items; len(items) > 0 {
			kept = append(kept, line)
		}
	}
	return kept
}

// values is the scope as Add entry's address carries it.
func (s EntryScope) values() url.Values {
	values := url.Values{"scope.side": {""}}
	for _, side := range s.Sides {
		values.Set("scope.side", side.Name())
	}
	if s.Item != uuid.Nil {
		values.Set("scope.item", s.Item.String())
	}
	if s.Table != uuid.Nil {
		values.Set("scope.table", s.Table.String())
	}
	return values
}

// scopeOf is the scope typed carries, a side it does not name none.
func scopeOf(typed url.Values) EntryScope {
	item, _ := uuid.Parse(typed.Get("scope.item"))
	table, _ := uuid.Parse(typed.Get("scope.table"))
	scope := EntryScope{Item: item, Table: table}
	if side, named := structure.SideNamed(typed.Get("scope.side")); named {
		scope.Sides = []structure.Side{side}
	}
	return scope
}
