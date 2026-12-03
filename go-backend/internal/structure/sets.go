// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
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

// A project's named column sets: each item points at one for its tables and one for its contracts, so a change to a set reaches every item using
// it (UC-013, FR-41, redix-api #193 R11).

// Set is a column set as its list shows it: how many columns it has and how many items use it, and the types a new item of which is offered it
// first, for its tables and for its contracts (G11).
type Set struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Columns      int        `json:"columns"`
	Items        int        `json:"items"`
	ForTables    []ItemType `json:"forTables"`
	ForContracts []ItemType `json:"forContracts"`
}

// SetsOf is projectID's column sets in order, as the app's Column sets lists them and the web's. The error is the database's.
func SetsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Set, error) {
	rows, err := read.ColumnSetsOf(ctx, projectID)
	columns, columnsErr := ColumnsOf(ctx, read, projectID)
	items, itemsErr := ItemsOf(ctx, read, projectID)
	slices.SortFunc(items, func(a, b Item) int { return strings.Compare(b.ID.String(), a.ID.String()) })
	var sets []Set
	for _, row := range rows {
		set := Set{ID: row.ID, Name: row.Name, Columns: len(columns[row.ID])}
		for _, item := range items {
			if item.SetID == row.ID || item.ContractsSetID == row.ID {
				set.Items++
			}
		}
		for _, itemType := range ItemTypes {
			at := slices.IndexFunc(items, func(item Item) bool { return ItemType(item.Type) == itemType })
			if at >= 0 && items[at].SetID == row.ID {
				set.ForTables = append(set.ForTables, itemType)
			}
			if at >= 0 && items[at].ContractsSetID == row.ID {
				set.ForContracts = append(set.ForContracts, itemType)
			}
		}
		sets = append(sets, set)
	}
	return sets, errors.Join(err, columnsErr, itemsErr)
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

// CreateSet adds the column set typed as name, with its two fixed columns, the entry's date and its amount (R7), as addSet does: the rule both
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
// added, by hand, by a project file's import or with a new project.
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

// DeleteSet removes setID with its columns while no item uses it, as deleteSet does: the rule both doors call. NotFound for a set the project does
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
	if slices.ContainsFunc(items, func(item Item) bool { return item.SetID == setID || item.ContractsSetID == setID }) {
		return changes.Refuse(http.StatusConflict, setInUse)
	}
	for _, column := range columns[setID] {
		if err := (change{c}).removeColumn(column); err != nil {
			return err
		}
	}
	return c.Remove("ColumnSets", setID, setFields(set), func() error { return c.Q.RemoveColumnSet(c.Ctx, setID) })
}

// GiveOwnColumns gives itemID a copy of the set it points at, for its contracts when ofContracts and for its tables otherwise, named as the item is
// - with a number when a set has the name -, and points it at the copy, so a change to it reaches no other item (G2, AC-41.3): the rule both doors
// call. NotFound for an item the project does not hold, or one that has no such set.
func GiveOwnColumns(c changes.Change, itemID uuid.UUID, ofContracts bool) error {
	before, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	after := before
	pointed := &after.SetID
	if ofContracts {
		pointed = &after.ContractsSetID
	}
	_, sets, err := setIn(c, *pointed)
	if err != nil {
		return err
	}
	columns, err := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	name := before.Name
	for copies := 2; refuseTaken(sets, uuid.Nil, name, setNameTaken, nameOfSet) != nil; copies++ {
		name = before.Name + " " + strconv.Itoa(copies)
	}
	if *pointed, err = AddSet(c, sets, name, columns[*pointed]); err != nil {
		return err
	}
	return change{c}.saveItem(before, after)
}

// ChooseSets points itemID at setID for its tables and contractsSetID for its contracts, as chooseSets does: the rule both doors call. Its entries
// keep every value (G3). NotFound for an item, or a set its type needs, that the project does not hold.
func ChooseSets(c changes.Change, itemID, setID, contractsSetID uuid.UUID) error {
	before, err := itemIn(c, itemID)
	if err != nil {
		return err
	}
	after := before
	after.SetID, after.ContractsSetID = setID, contractsSetID
	if after, err = withSetsOf(c, after); err != nil {
		return err
	}
	return change{c}.saveItem(before, after)
}

// withSetsOf is item pointing at the sets its type needs alone - one for its tables, unless it holds contracts only, and one for its contracts,
// when it holds them -, each a set of the change's project: changes.NotFound for another.
func withSetsOf(c changes.Change, item Item) (Item, error) {
	itemType := ItemType(item.Type)
	if itemType == ContractorPayments {
		item.SetID = uuid.Nil
	} else if _, _, err := setIn(c, item.SetID); err != nil {
		return item, err
	}
	if !itemType.takesContracts() {
		item.ContractsSetID = uuid.Nil
	} else if _, _, err := setIn(c, item.ContractsSetID); err != nil {
		return item, err
	}
	return item, nil
}
