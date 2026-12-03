// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"cmp"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// An item's tables, one list whatever each is - one a person named or a contract's -, each with its own columns (redix-api #193 R22,
// R23): adding, naming, ordering and removing them, choosing their columns, and their percentages (redix-api #129, #148).

// SetTablePercentages sets whether itemID's sheet calculates each table's percentage of the whole (AC-46.9): the rule both doors call, the app's
// route and the web's Categories and items (redix-api #174). NotFound for an item the project does not hold.
func SetTablePercentages(c changes.Change, itemID uuid.UUID, isOn bool) error {
	return changeItem(c, itemID, func(item *Item) { item.ShowsTablePercentages = isOn })
}

// NextTable is a table of item named name with the columns of setID, after the item's tables (AC-46.8), not kept yet: refused as refuseSet says. Where a
// named table and a contract each begin.
func NextTable(c changes.Change, item Item, name string, setID uuid.UUID) (store.ItemTable, error) {
	return store.ItemTable{ID: uuid.Must(uuid.NewV7()), ItemID: item.ID, Name: name, SetID: setID,
		SortOrder: nextPlace(item.Tables, func(table Table) int64 { return table.SortOrder })}, refuseSet(c, setID)
}

// refuseSet refuses setID as a table's columns: setNeeded (400) when none is chosen, as in a project that has no column set yet (R44); NotFound for a
// set the project does not hold.
func refuseSet(c changes.Change, setID uuid.UUID) error {
	if setID == uuid.Nil {
		return changes.Refuse(http.StatusBadRequest, setNeeded)
	}
	_, _, err := setIn(c, setID)
	return err
}

// tableName is the name kept for tableID of item when name is typed: none for the item's own, which a table without a name shows, whatever the item is
// called (R30); invalidName (400) for one past 100 letters, tableNameTaken (409) for another named table's of the item (G14).
func tableName(item Item, tableID uuid.UUID, name string) (string, error) {
	named, ok := naming.Named(cmp.Or(strings.TrimSpace(name), item.Name))
	if !ok {
		return "", changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	err := refuseTaken(item.Tables, tableID, named, tableNameTaken, func(table Table) (uuid.UUID, string) {
		if table.Kind != NamedTable {
			return table.ID, ""
		}
		return table.ID, table.Title
	})
	if named == item.Name {
		named = ""
	}
	return named, err
}

// AddTable adds the table typed as name with the columns of setID last among item's tables (R22), refused as tableName and NextTable say. The one way
// a named table is added, by hand or by a project file's import.
func AddTable(c changes.Change, item Item, name string, setID uuid.UUID) (Table, error) {
	named, err := tableName(item, uuid.Nil, name)
	if err != nil {
		return Table{}, err
	}
	row, err := NextTable(c, item, named, setID)
	if err != nil {
		return Table{}, err
	}
	table := Table{row, cmp.Or(named, item.Name), NamedTable, true}
	return table, change{c}.saveTable(Table{}, table)
}

// EditTable gives the table before of item the columns of setID, its entries keeping every value (R22, R23, G15), and the name typed when it is a
// named one from now on: a contract shows its contractor's name. A table turned into a contract, or back, is given its new kind,
// which tableHasEntries (409) refuses once an entry is in it (D30). Refused as tableName and refuseSet say.
func EditTable(c changes.Change, item Item, before Table, kind TableKind, name string, setID uuid.UUID) error {
	if err := refuseSet(c, setID); err != nil {
		return err
	}
	after := before
	after.Kind, after.Name, after.SetID = kind, "", setID
	if kind == NamedTable {
		named, err := tableName(item, before.ID, name)
		if err != nil {
			return err
		}
		after.Name = named
	}
	if kind != before.Kind {
		if err := refuseHoldingEntries(c, before.ID); err != nil {
			return err
		}
	}
	return change{c}.saveTable(before, after)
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

// refuseHoldingEntries refuses tableHasEntries (409) when an entry is in tableID: it is then not removed, nor turned into a contract or back (G16,
// D30).
func refuseHoldingEntries(c changes.Change, tableID uuid.UUID) error {
	holds, err := c.Q.TableHasEntries(c.Ctx, tableID)
	return errors.Join(err, conflictIf(holds, tableHasEntries))
}

// RemoveTable removes table while no entry is in it (G16): tableHasEntries (409).
func RemoveTable(c changes.Change, table Table) error {
	if err := refuseHoldingEntries(c, table.ID); err != nil {
		return err
	}
	return c.Remove("ItemTables", table.ID, tableFields(table), func() error { return c.Q.RemoveTable(c.Ctx, table.ID) })
}

// GiveOwnColumns gives tableID of itemID a copy of its columns, named as the table is - with a number when a set has the name -, so a change to it
// reaches no other table (G2, AC-41.3): the rule both doors call. NotFound for either not the project's.
func GiveOwnColumns(c changes.Change, itemID, tableID uuid.UUID) error {
	_, before, err := TableIn(c, itemID, tableID)
	if err != nil {
		return err
	}
	sets, err := c.Q.ColumnSetsOf(c.Ctx, c.ProjectID)
	columns, columnsErr := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err := errors.Join(err, columnsErr); err != nil {
		return err
	}
	name := before.Title
	for copies := 2; refuseTaken(sets, uuid.Nil, name, setNameTaken, nameOfSet) != nil; copies++ {
		name = before.Title + " " + strconv.Itoa(copies)
	}
	after := before
	if after.SetID, err = AddSet(c, sets, name, columns[before.SetID]); err != nil {
		return err
	}
	return change{c}.saveTable(before, after)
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
		func(table Table, place int64) Table { table.SortOrder = place; return table }, change{c}.saveTable)
}
