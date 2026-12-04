// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A project's named column sets: each table of an item points at one, so a change to a set reaches every table using it (UC-013, FR-41, redix-api
// #193 R11, R23).

// Set is a column set as its list shows it: how many columns it has and how many tables use it, the types of item a new table of which is offered it
// first, and whether a new contract is: the set their last one was given (G11, D25).
type Set struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Columns      int        `json:"columns"`
	Tables       int        `json:"tables"`
	ForTables    []ItemType `json:"forTables"`
	ForContracts bool       `json:"forContracts"`
}

// SetsOf is projectID's column sets in order, as the app's Column sets lists them and the web's. The error is the database's.
func SetsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Set, error) {
	rows, err := read.ColumnSetsOf(ctx, projectID)
	columns, columnsErr := ColumnsOf(ctx, read, projectID)
	items, itemsErr := ItemsOf(ctx, read, projectID)
	last := map[ItemType]Table{}
	lastContract := Table{}
	used := map[uuid.UUID]int{}
	for _, item := range items {
		for _, table := range item.Tables {
			used[table.SetID]++
			if table.Kind == ContractTable {
				lastContract = later(lastContract, table)
			} else {
				last[ItemType(item.Type)] = later(last[ItemType(item.Type)], table)
			}
		}
	}
	var sets []Set
	for _, row := range rows {
		set := Set{ID: row.ID, Name: row.Name, Columns: len(columns[row.ID]), Tables: used[row.ID], ForContracts: lastContract.SetID == row.ID}
		for _, itemType := range ItemTypes {
			if last[itemType].SetID == row.ID {
				set.ForTables = append(set.ForTables, itemType)
			}
		}
		sets = append(sets, set)
	}
	return sets, errors.Join(err, columnsErr, itemsErr)
}

// later is whichever of the two tables was added last, by its id, which is the time it was made.
func later(a, b Table) Table {
	if strings.Compare(a.ID.String(), b.ID.String()) > 0 {
		return a
	}
	return b
}

// setIn is setID of the change's project, with every set of it: changes.NotFound for one the project does not hold.
func setIn(c changes.Change, setID uuid.UUID) (store.ColumnSet, []store.ColumnSet, error) {
	sets, err := c.Q.ColumnSetsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return store.ColumnSet{}, nil, err
	}
	at := slices.IndexFunc(sets, func(set store.ColumnSet) bool { return set.ID == setID })
	if at < 0 {
		return store.ColumnSet{}, nil, changes.NotFound
	}
	return sets[at], sets, nil
}

// refuseTaken refuses code, a conflict, when another of rows than id has the name name.
func refuseTaken[T any](rows []T, id uuid.UUID, name, code string, of func(T) (uuid.UUID, string)) error {
	taken := slices.ContainsFunc(rows, func(row T) bool { other, named := of(row); return other != id && named == name })
	return conflictIf(taken, code)
}

func nameOfSet(row store.ColumnSet) (uuid.UUID, string) { return row.ID, row.Name }

// FixedColumns is the four columns every set has, the entry's date, its movement type, its account and its amount (R7, R47, R60).
func FixedColumns() []Column {
	return []Column{{Key: NewKey(), Name: "التاريخ", Holds: EntryDate, IsRequired: true, ShowInReports: true},
		{Key: NewKey(), Name: "نوع الحركة", Holds: Movement, IsRequired: true, ShowInReports: true},
		{Key: NewKey(), Name: "الحساب", Holds: Account, IsRequired: true, ShowInReports: true},
		{Key: NewKey(), Name: "المبلغ", Holds: EntryAmount, IsRequired: true, ShowInReports: true}}
}

// CreateSet adds the column set typed as name, with its four fixed columns (R7, R47, R60), as addSet does: the rule both
// doors call. invalidName (400); setNameTaken (409).
func CreateSet(c changes.Change, name string) (uuid.UUID, error) {
	named, ok := naming.Named(name)
	if !ok {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	sets, err := c.Q.ColumnSetsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return uuid.Nil, err
	}
	return AddSet(c, sets, named, FixedColumns())
}

// AddSet adds the column set named name with columns, each in its order, after sets, the project's own: setNameTaken (409). The one way a set is
// added, by hand or by a project file's import.
func AddSet(c changes.Change, sets []store.ColumnSet, name string, columns []Column) (uuid.UUID, error) {
	if err := refuseTaken(sets, uuid.Nil, name, setNameTaken, nameOfSet); err != nil {
		return uuid.Nil, err
	}
	set := store.ColumnSet{ID: uuid.Must(uuid.NewV7()), ProjectID: c.ProjectID, Name: name, SortOrder: nextPlace(sets, func(row store.ColumnSet) int64 { return row.SortOrder })}
	if err := (change{c}).saveSet(store.ColumnSet{}, set); err != nil {
		return uuid.Nil, err
	}
	for place, column := range columns {
		column.ID, column.setID, column.sortOrder = uuid.Must(uuid.NewV7()), set.ID, int64(place)
		if err := (change{c}).saveColumn(Column{}, column); err != nil {
			return uuid.Nil, err
		}
	}
	return set.ID, nil
}

// RenameSet names setID name, as renameSet does: the rule both doors call. NotFound for a set the project does not hold; invalidName (400);
// setNameTaken (409).
func RenameSet(c changes.Change, setID uuid.UUID, name string) error {
	named, ok := naming.Named(name)
	if !ok {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, sets, err := setIn(c, setID)
	if err != nil {
		return err
	}
	if err := refuseTaken(sets, setID, named, setNameTaken, nameOfSet); err != nil {
		return err
	}
	after := before
	after.Name = named
	return change{c}.saveSet(before, after)
}

// DeleteSet removes setID with its columns while no table uses it, as deleteSet does: the rule both doors call. NotFound for a set the project does
// not hold; setInUse (409).
func DeleteSet(c changes.Change, setID uuid.UUID) error {
	set, _, err := setIn(c, setID)
	if err != nil {
		return err
	}
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID)
	columns, columnsErr := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err := errors.Join(err, columnsErr); err != nil {
		return err
	}
	for _, item := range items {
		if slices.ContainsFunc(item.Tables, func(table Table) bool { return table.SetID == setID }) {
			return changes.Refuse(http.StatusConflict, setInUse)
		}
	}
	for _, column := range columns[setID] {
		if err := (change{c}).removeColumn(column); err != nil {
			return err
		}
	}
	return c.Remove("ColumnSets", setID, setFields(set), func() error { return c.Q.RemoveColumnSet(c.Ctx, setID) })
}
