// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// A set's columns: adding, ordering, editing and removing them (UC-013, FR-41, BR-20, BR-21, redix-api #193).

// ColumnRequest is a new column as the app sends it; ListID is the project's list it offers, for one holding a list alone.
type ColumnRequest struct {
	Name          string    `json:"name"`
	Holds         Holds     `json:"holds"`
	ListID        uuid.UUID `json:"listId,omitzero"`
	IsRequired    bool      `json:"isRequired"`
	ShowInReports bool      `json:"showInReports"`
}

// EditRequest is what a column becomes; what it holds is not here, because it never changes (BR-21).
type EditRequest struct {
	Name          string `json:"name"`
	IsRequired    bool   `json:"isRequired"`
	ShowInReports bool   `json:"showInReports"`
}

// ColumnsIn is the columns of setID of projectID, in order, as columns answers them: the rule both doors call. changes.NotFound for a set the
// project does not hold; any other error is the database's.
func ColumnsIn(ctx context.Context, read *store.Queries, projectID, setID uuid.UUID) ([]Column, error) {
	return columnsIn(changes.Change{Ctx: ctx, Q: read, ProjectID: projectID}, setID)
}

// columnsIn is the columns of setID, in order: changes.NotFound for a set the change's project does not hold.
func columnsIn(c changes.Change, setID uuid.UUID) ([]Column, error) {
	if _, _, err := setIn(c, setID); err != nil {
		return nil, err
	}
	columns, err := ColumnsOf(c.Ctx, c.Q, c.ProjectID)
	return columns[setID], err
}

// columnIn is columnID of setID, and the set's columns: changes.NotFound for a column not the project's.
func columnIn(c changes.Change, setID, columnID uuid.UUID) (Column, []Column, error) {
	columns, err := columnsIn(c, setID)
	if err != nil {
		return Column{}, nil, err
	}
	at := slices.IndexFunc(columns, func(column Column) bool { return column.ID == columnID })
	if at < 0 {
		return Column{}, nil, changes.NotFound
	}
	return columns[at], columns, nil
}

// ColumnOf is columnID of setID: changes.NotFound for a column not the project's.
func ColumnOf(c changes.Change, setID, columnID uuid.UUID) (Column, error) {
	column, _, err := columnIn(c, setID, columnID)
	return column, err
}

func nameOfColumn(column Column) (uuid.UUID, string) { return column.ID, column.Name }

// CreateColumn adds the column typed to setID as addColumn does, before the amount while the amount is last (R54), so the total keeps the end of the
// row: the rule both doors call. The refusals of AddColumn.
func CreateColumn(c changes.Change, setID uuid.UUID, typed ColumnRequest) error {
	columns, err := columnsIn(c, setID)
	if err != nil {
		return err
	}
	if err := AddColumn(c, setID, typed); err != nil {
		return err
	}
	last := len(columns) - 1
	if last < 0 || columns[last].Holds != EntryAmount {
		return nil
	}
	moved := columns[last] // the added column took the place after it
	moved.sortOrder += 2
	return change{c}.saveColumn(columns[last], moved)
}

// CreateListColumn adds a list named name with its choices and a column of it, named as it, to setID, all of it or nothing (R53), as addListColumn
// does: the rule both doors call. The refusals of CreateList and CreateColumn.
func CreateListColumn(c changes.Change, setID uuid.UUID, name string, choices []string) error {
	listID, err := CreateList(c, name, choices)
	if err != nil {
		return err
	}
	return CreateColumn(c, setID, ColumnRequest{Name: name, Holds: List, ListID: listID, ShowInReports: true})
}

// AddColumn adds the column typed at the end of setID, so every item using the set asks it (AC-41.1): how a project file's import adds it too.
// NotFound for a set the project does not hold; invalidName, and invalidHolds for a list that is not the project's (400); columnNameTaken, and
// holdsTaken for what a column of the set holds already, as one holds each fixed column (409).
func AddColumn(c changes.Change, setID uuid.UUID, typed ColumnRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	columns, err := columnsIn(c, setID)
	if err != nil {
		return err
	}
	lists, err := c.Q.ListsOf(c.Ctx, c.ProjectID)
	if err != nil {
		return err
	}
	isList := slices.ContainsFunc(lists, func(list store.List) bool { return list.ID == typed.ListID })
	if isList != (typed.Holds == List) {
		return changes.Refuse(http.StatusBadRequest, invalidHolds)
	}
	column := Column{ID: uuid.Must(uuid.NewV7()), Key: NewKey(), Name: name, Holds: typed.Holds, IsRequired: typed.IsRequired || typed.Holds.IsFixed(),
		ShowInReports: typed.ShowInReports || typed.Holds.IsFixed(), ListID: typed.ListID, setID: setID,
		sortOrder: nextPlace(columns, func(one Column) int64 { return one.sortOrder })}
	if err := refuseTaken(columns, uuid.Nil, column.Name, columnNameTaken, nameOfColumn); err != nil {
		return err
	}
	if _, taken := Held(columns, column.Holds); taken && !column.Holds.IsValue() {
		return changes.Refuse(http.StatusConflict, holdsTaken)
	}
	return change{c}.saveColumn(Column{}, column)
}

// NewKey is the key of a new column, which an entry keeps the column's value under and which no code names (R15).
func NewKey() string { return strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", "") }

// ReorderColumns puts setID's columns in the order ids gives, the fixed ones too (BR-20), as reorderColumns does: the rule both doors
// call. NotFound for a set the project does not hold; invalidOrder (400) for ids that are not exactly its columns.
func ReorderColumns(c changes.Change, setID uuid.UUID, ids []uuid.UUID) error {
	columns, err := columnsIn(c, setID)
	if err != nil {
		return err
	}
	return reorder(columns, ids, func(column Column) uuid.UUID { return column.ID },
		func(column Column, place int64) Column { column.sortOrder = place; return column }, change{c}.saveColumn)
}

// EditColumn makes columnID of setID as typed, as editColumn does: the rule both doors call. NotFound for a column not the project's; invalidName
// (400); columnNameTaken, and fixedColumn for more than a new name on a fixed one (409, BR-20).
func EditColumn(c changes.Change, setID, columnID uuid.UUID, typed EditRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, columns, err := columnIn(c, setID, columnID)
	if err != nil {
		return err
	}
	if err := refuseTaken(columns, columnID, name, columnNameTaken, nameOfColumn); err != nil {
		return err
	}
	after := before
	after.Name, after.IsRequired, after.ShowInReports = name, typed.IsRequired, typed.ShowInReports
	if before.Holds.IsFixed() && (after.IsRequired != before.IsRequired || after.ShowInReports != before.ShowInReports) {
		return changes.Refuse(http.StatusConflict, fixedColumn)
	}
	return change{c}.saveColumn(before, after)
}

// RemoveColumn removes columnID of setID with its History line, and is the column removed, whose values entries.DeleteColumn then takes off the
// entries (R7, D2). NotFound for a column not the project's; fixedColumn (409) for a fixed one (BR-20).
func RemoveColumn(c changes.Change, setID, columnID uuid.UUID) (Column, error) {
	column, _, err := columnIn(c, setID, columnID)
	if err != nil {
		return column, err
	}
	if column.Holds.IsFixed() {
		return column, changes.Refuse(http.StatusConflict, fixedColumn)
	}
	return column, change{c}.removeColumn(column)
}
