// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
)

// An item's tables, one list whatever each is - one a person named or a contract's -, each with its own columns (redix-api #193 R22,
// R23): adding, naming, ordering and removing them, and choosing their columns (redix-api #129, #148); a partner's table in «توزيعات الأرباح» with
// the capital table it is for (redix-api #226 D2).

// Ticked is one of the project's columns a table takes, and whether the table's entries must give it (redix-api #196 R3, R8).
type Ticked struct {
	ColumnID   uuid.UUID `json:"columnId"`
	IsRequired bool      `json:"isRequired"`
}

// NextTable is a new table of item named name, after the item's tables (AC-46.8), not kept yet, refused as tableName says: where a named table and
// a contract each begin, a contract named as any table is (redix-api #197).
func NextTable(item Item, name string) (store.ItemTable, error) {
	return Placed(item, store.ItemTable{ID: uuid.Must(uuid.NewV7())}, name)
}

// Placed is table named name in item, refused as tableName says, put after the item's tables when it is not one of them yet: where a table begins,
// and where a contract amended goes (redix-api #197).
func Placed(item Item, table store.ItemTable, name string) (store.ItemTable, error) {
	named, err := tableName(item, table.ID, name)
	if table.ItemID != item.ID {
		table.ItemID, table.SortOrder = item.ID, nextPlace(item.Tables, func(table Table) int64 { return table.SortOrder })
	}
	table.Name = named
	return table, err
}

// TableColumns is the columns of the change's project a table with the columns ticked takes, in the project's order: every fixed one whether ticked
// or not (R7), the three besides the description required whatever was typed (R8, R13), a toggle never (redix-api #211 R16). unknownColumn (400)
// for a column the project does not hold; oneMinus (400) for two minus columns, the movement type and a toggle or two toggles, so no entry
// counts two minuses as a plus (findings row 517).
func TableColumns(c changes.Change, ticked []Ticked) ([]Ticked, error) {
	columns, err := ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return nil, err
	}
	chosen := map[uuid.UUID]Ticked{}
	for _, tick := range ticked {
		chosen[tick.ColumnID] = tick
	}
	var taken []Ticked
	minuses := 0
	for _, column := range columns {
		tick, isTicked := chosen[column.ID]
		delete(chosen, column.ID)
		if isTicked && column.Holds.IsMinus() {
			minuses++
		}
		if isTicked || column.Holds.IsFixed() {
			taken = append(taken, Ticked{ColumnID: column.ID, IsRequired: (tick.IsRequired && column.Holds.MayBeAsked()) || column.Holds.IsAlwaysRequired()})
		}
	}
	if len(chosen) > 0 {
		return nil, changes.Refuse(http.StatusBadRequest, unknownColumn)
	}
	if minuses > 1 {
		return nil, changes.Refuse(http.StatusBadRequest, oneMinus)
	}
	return taken, nil
}

// LastTicked is the columns a new table is offered first (D25, redix-api #196 G10): what the last contract's table ticked, when isContract, and
// otherwise what the last other table of an item of side ticked; nothing before the first.
func LastTicked(items []Item, side Side, isContract bool) []Ticked {
	var last Table
	for _, item := range items {
		for _, table := range item.Tables {
			if (table.Kind == ContractTable) == isContract && (isContract || Side(item.Side) == side) {
				last = later(last, table)
			}
		}
	}
	return last.Columns
}

// later is whichever of the two tables was added last, by its id, which is the time it was made.
func later(a, b Table) Table {
	if strings.Compare(a.ID.String(), b.ID.String()) > 0 {
		return a
	}
	return b
}

// tableName is the name kept for tableID of item when name is typed: none for the item's own, which a table without a name shows, whatever the item is
// called (R30); invalidName (400) for one past 100 letters, tableNameTaken (409) for another table's of the item, a contract's too (G14,
// redix-api #197).
func tableName(item Item, tableID uuid.UUID, name string) (string, error) {
	named, ok := naming.Named(cmp.Or(strings.TrimSpace(name), item.Name))
	if !ok {
		return "", changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	err := refuseTaken(item.Tables, tableID, named, tableNameTaken, func(table Table) (uuid.UUID, string) { return table.ID, table.Title })
	if named == item.Name {
		named = ""
	}
	return named, err
}

// AddTable adds the table typed as name, with the columns ticked, last among item's tables (R22, redix-api #196 R3); in «توزيعات الأرباح», the
// partner's table in «رأس المال» capitalTableID names is the one it is for, uuid.Nil in any other item (redix-api #226 D2). Refused as tableName,
// TableColumns and refuseCapital say. The one way a named table is added, by hand or by a project file's import.
func AddTable(c changes.Change, item Item, name string, ticked []Ticked, capitalTableID uuid.UUID) (Table, error) {
	next, err := NextTable(item, name)
	if err != nil {
		return Table{}, err
	}
	columns, err := TableColumns(c, ticked)
	if err != nil {
		return Table{}, err
	}
	if err := refuseCapital(c, item, capitalTableID); err != nil {
		return Table{}, err
	}
	table := Table{ItemTable: next, Title: cmp.Or(next.Name, item.Name), Kind: NamedTable, IsActive: true, Columns: columns, CapitalTableID: capitalTableID}
	return table, saveTable(c, Table{}, table)
}

// refuseCapital refuses capitalTableID as the capital table of a table of item, new or edited: invalidCapitalTable (400) unless it is a table of the
// project's «رأس المال» for a table of «توزيعات الأرباح», and uuid.Nil for any other item's (D2); capitalTableTaken (409) for one a partner's table is
// already for (D6).
func refuseCapital(c changes.Change, item Item, capitalTableID uuid.UUID) error {
	if BuiltIn(item.BuiltIn) != Distributions {
		return badRequestIf(capitalTableID != uuid.Nil, invalidCapitalTable)
	}
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID, c.Language)
	if err != nil {
		return err
	}
	capital := BuiltInItem(items, Capital)
	isCapital := slices.ContainsFunc(capital.Tables, func(table Table) bool { return table.ID == capitalTableID })
	isTaken := slices.ContainsFunc(item.Tables, func(table Table) bool { return table.CapitalTableID == capitalTableID })
	return cmp.Or(badRequestIf(!isCapital, invalidCapitalTable), conflictIf(isTaken, capitalTableTaken))
}

// BuiltInItem is the built-in item of items that builtIn names; an empty Item in a project not approved yet, which holds none (redix-api #226 D0).
func BuiltInItem(items []Item, builtIn BuiltIn) Item {
	for _, item := range items {
		if BuiltIn(item.BuiltIn) == builtIn {
			return item
		}
	}
	return Item{}
}

// TickNewContract gives tableID, a contract just added, the columns ticked, refused as TableColumns says, in the contract's own line of creation:
// one action, one line of the History (UC-069, redix-api #196 R3).
func TickNewContract(c changes.Change, tableID uuid.UUID, ticked []Ticked) error {
	columns, err := TableColumns(c, ticked)
	if err != nil {
		return err
	}
	return tick(c, Table{}, Table{ID: tableID, Columns: columns})
}

// TickColumns gives tableID the columns ticked, refused as TableColumns says: what a contract's table ticks, its row the contract's own to keep.
func TickColumns(c changes.Change, itemID, tableID uuid.UUID, ticked []Ticked) error {
	_, before, err := TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	after := before
	if after.Columns, err = TableColumns(c, ticked); err != nil {
		return err
	}
	return saveTable(c, before, after)
}

// EditTable gives the table before the columns ticked; a column unticked leaves the entries its value, which entries.EditTable takes off (redix-api
// #196 G1). It gives the table the name typed, a contract's as any table's (redix-api #197), and item as its item, last among its tables when it
// was another's (redix-api #200). A table turned into a contract, or back, is given its new kind, entries in it or not, whose kind
// entries.EditTable changes with it (the owner, 7 Dec 2026). A partner's table in «توزيعات الأرباح» is given capitalTableID as the table of
// «رأس المال» it is for, uuid.Nil keeping its own (the owner, 26 Dec 2026). Refused as Placed, TableColumns and refuseCapital say.
func EditTable(c changes.Change, item Item, before Table, kind TableKind, name string, ticked []Ticked, capitalTableID uuid.UUID) error {
	columns, err := TableColumns(c, ticked)
	if err != nil {
		return err
	}
	after := before
	after.Kind, after.Columns = kind, columns
	if capitalTableID != uuid.Nil && capitalTableID != before.CapitalTableID {
		if err := refuseCapital(c, item, capitalTableID); err != nil {
			return err
		}
		after.CapitalTableID = capitalTableID
	}
	if after.ItemTable, err = Placed(item, before.ItemTable, name); err != nil {
		return err
	}
	return saveTable(c, before, after)
}

// TableIn is tableID of itemID with the item, or changes.NotFound for either not the project's.
func TableIn(c changes.Change, itemID, tableID uuid.UUID) (Item, Table, error) {
	item, err := ItemIn(c, itemID)
	if err != nil {
		return item, Table{}, err
	}
	at := slices.IndexFunc(item.Tables, func(table Table) bool { return table.ID == tableID })
	if at < 0 {
		return item, Table{}, changes.NotFound
	}
	return item, item.Tables[at], nil
}

// RemoveTable removes table while no entry is in it, one removed after its approval among them (G16): tableHasEntries (409); capitalTableNamed
// (409) for a capital table a partner's table in «توزيعات الأرباح» is for (redix-api #226 G3).
func RemoveTable(c changes.Change, table Table) error {
	holds, err := c.Q.TableHasEntries(c.Ctx, table.ID)
	isNamed, namedErr := c.Q.CapitalTableIsNamed(c.Ctx, table.ID)
	if err := errors.Join(err, namedErr, conflictIf(holds, tableHasEntries), conflictIf(isNamed, capitalTableNamed)); err != nil {
		return err
	}
	return c.Remove("ItemTables", table.ID, tableFields(table), func() error { return c.Q.RemoveTable(c.Ctx, table.ID) })
}

// ReorderTables puts all of itemID's tables in the order ids gives, the order of its sheet (AC-46.8), as reorderTables does: the rule both doors call,
// the app's route and the web's Tables (redix-api #174). NotFound for an item the project does not hold; invalidOrder (400) for ids that are not
// exactly them.
func ReorderTables(c changes.Change, itemID uuid.UUID, ids []uuid.UUID) error {
	item, err := ItemIn(c, itemID)
	if err != nil {
		return err
	}
	return reorder(item.Tables, ids, func(table Table) uuid.UUID { return table.ID },
		func(table Table, place int64) Table { table.SortOrder = place; return table },
		func(before, after Table) error { return saveTable(c, before, after) })
}
