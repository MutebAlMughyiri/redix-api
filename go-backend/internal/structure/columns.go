// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"net/http"
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/google/uuid"
)

// The project's columns, made once on Columns and ticked by its tables: adding, naming, ordering and removing them, and a list column's choices
// (UC-013, FR-41, BR-20, BR-21, redix-api #196 R2, D2 to D6).

// ColumnRequest is a new column as the app sends it: its name, what it holds, whether reports print it and its action (redix-api #211 R3); a list
// column's choices, in order (D4).
type ColumnRequest struct {
	Name          string   `json:"name"`
	Holds         Holds    `json:"holds"`
	ShowInReports bool     `json:"showInReports"`
	Action        Action   `json:"action,omitzero"`
	Choices       []string `json:"choices,omitzero"`
}

// EditRequest is what a column becomes, its action always sent so an edit never drops one (redix-api #211 R3); what it holds is not here, because
// it never changes (BR-21, D6).
type EditRequest struct {
	Name          string `json:"name"`
	ShowInReports bool   `json:"showInReports"`
	Action        Action `json:"action"`
}

// ChoiceRequest is a choice as the app sends it, new or edited; a new one is offered whatever IsOffered says.
type ChoiceRequest struct {
	Name      string `json:"name"`
	IsOffered bool   `json:"isOffered,omitzero"`
}

// StartingColumns is the columns every project has from its approval, each printed (BR-20, redix-api #196 R7, D7): the four fixed ones every table
// ticks, the entry's date, its description, its account and its amount, and the movement type, which counts «سحب مبلغ» × −1 and a table ticks
// or not (redix-api #211 D7).
func StartingColumns() []Column {
	return []Column{{Name: "التاريخ", Holds: EntryDate}, {Name: "الوصف", Holds: Description}, {Name: "نوع الحركة", Holds: Movement, Action: Negate},
		{Name: "الحساب", Holds: Account}, {Name: "المبلغ", Holds: EntryAmount}}
}

// AddStartingColumns gives the change's project the starting columns it does not have yet, after its own: what an approved project starts with (D7).
func AddStartingColumns(c changes.Change) error {
	columns, err := ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	for _, starting := range StartingColumns() {
		if _, held := Held(columns, starting.Holds); held {
			continue
		}
		starting.ID, starting.Key, starting.ShowInReports, starting.sortOrder = uuid.Must(uuid.NewV7()), NewKey(), true, nextPlace(columns, placeOfColumn)
		if err := saveColumn(c, Column{}, starting); err != nil {
			return err
		}
		columns = append(columns, starting)
	}
	return nil
}

// refuseAction refuses invalidAction (400) for an action on a column holding what never acts (redix-api #211 R17, D10).
func refuseAction(holds Holds, action Action) error {
	if action != NoAction && !holds.MayAct() {
		return changes.Refuse(http.StatusBadRequest, invalidAction)
	}
	return nil
}

func placeOfColumn(column Column) int64 { return column.sortOrder }

func nameOfColumn(column Column) (uuid.UUID, string) { return column.ID, column.Name }

// ColumnIn is columnID of the change's project, with every column of it: changes.NotFound for a column the project does not hold.
func ColumnIn(c changes.Change, columnID uuid.UUID) (Column, []Column, error) {
	columns, err := ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return Column{}, nil, err
	}
	at := slices.IndexFunc(columns, func(column Column) bool { return column.ID == columnID })
	if at < 0 {
		return Column{}, nil, changes.NotFound
	}
	return columns[at], columns, nil
}

// AddColumn adds the column typed last among the project's, a list column with its choices, a blank one left out (D4), all of it or nothing, as
// addColumn does: the rule both doors call, and how a project file's import adds one. invalidName, invalidAction (400); columnNameTaken,
// holdsTaken for a fact of the entry a column of the project holds already, as it holds each fixed one, and choiceNameTaken (409).
func AddColumn(c changes.Change, typed ColumnRequest) (uuid.UUID, error) {
	name, named := naming.Named(typed.Name)
	if !named {
		return uuid.Nil, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	if err := refuseAction(typed.Holds, typed.Action); err != nil {
		return uuid.Nil, err
	}
	columns, err := ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return uuid.Nil, err
	}
	if err := refuseTaken(columns, uuid.Nil, name, columnNameTaken, nameOfColumn); err != nil {
		return uuid.Nil, err
	}
	if _, taken := Held(columns, typed.Holds); taken && !typed.Holds.IsValue() {
		return uuid.Nil, changes.Refuse(http.StatusConflict, holdsTaken)
	}
	column := Column{ID: uuid.Must(uuid.NewV7()), Key: NewKey(), Name: name, Holds: typed.Holds, ShowInReports: typed.ShowInReports || typed.Holds.IsFixed(),
		Action: typed.Action, sortOrder: nextPlace(columns, placeOfColumn)}
	if err := saveColumn(c, Column{}, column); err != nil {
		return uuid.Nil, err
	}
	for _, choice := range typed.Choices {
		if typed.Holds != List {
			break
		}
		if strings.TrimSpace(choice) == "" {
			continue
		}
		if err := CreateChoice(c, column.ID, ChoiceRequest{Name: choice}); err != nil {
			return uuid.Nil, err
		}
	}
	return column.ID, nil
}

// NewKey is the key of a new column, which an entry keeps the column's value under and which no code names (R15).
func NewKey() string { return strings.ReplaceAll(uuid.Must(uuid.NewV7()).String(), "-", "") }

// ReorderColumns puts the project's columns in the order ids gives, the fixed ones too, the order of every table and of Add entry (D3), as
// reorderColumns does: the rule both doors call. invalidOrder (400) for ids that are not exactly its columns.
func ReorderColumns(c changes.Change, ids []uuid.UUID) error {
	columns, err := ProjectColumnsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return err
	}
	return reorder(columns, ids, func(column Column) uuid.UUID { return column.ID },
		func(column Column, place int64) Column { column.sortOrder = place; return column },
		func(before, after Column) error { return saveColumn(c, before, after) })
}

// EditColumn names columnID as typed, in every table ticking it (D5), says whether reports print it and sets its action, as editColumn does: the
// rule both doors call, entries.EditColumn first refusing an action its entries count (redix-api #211 D4). NotFound for a column the project does
// not hold; invalidName, invalidAction (400); columnNameTaken, and fixedColumn for more than a new name on a fixed one (409, BR-20).
func EditColumn(c changes.Change, columnID uuid.UUID, typed EditRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	before, columns, err := ColumnIn(c, columnID)
	if err != nil {
		return err
	}
	if err := refuseAction(before.Holds, typed.Action); err != nil {
		return err
	}
	if err := refuseTaken(columns, columnID, name, columnNameTaken, nameOfColumn); err != nil {
		return err
	}
	if before.Holds.IsFixed() && !typed.ShowInReports {
		return changes.Refuse(http.StatusConflict, fixedColumn)
	}
	after := before
	after.Name, after.ShowInReports, after.Action = name, typed.ShowInReports, typed.Action
	return saveColumn(c, before, after)
}

// RemoveColumn takes columnID off every table ticking it and removes it with its choices, each with its History line, and is the column removed,
// whose values entries.DeleteColumn then takes off the entries (R7, D2, redix-api #196 G3). NotFound for a column the project does not hold;
// fixedColumn (409) for a fixed one (BR-20).
func RemoveColumn(c changes.Change, columnID uuid.UUID) (Column, error) {
	column, _, err := ColumnIn(c, columnID)
	if err != nil {
		return column, err
	}
	if column.Holds.IsFixed() {
		return column, changes.Refuse(http.StatusConflict, fixedColumn)
	}
	items, err := ItemsOf(c.Ctx, c.Q, c.ProjectID)
	if err != nil {
		return column, err
	}
	for _, item := range items {
		for _, table := range item.Tables {
			after := table
			after.Columns = slices.DeleteFunc(slices.Clone(table.Columns), func(tick Ticked) bool { return tick.ColumnID == columnID })
			if len(after.Columns) == len(table.Columns) {
				continue
			}
			if err := saveTable(c, table, after); err != nil {
				return column, err
			}
		}
	}
	for _, choice := range column.Choices {
		if err := removeChoice(c, columnID, choice); err != nil {
			return column, err
		}
	}
	return column, removeColumn(c, column)
}

// listColumnIn is columnID of the change's project when it holds a list: NotFound for a column the project does not hold, invalidHolds (400) for
// one holding something else.
func listColumnIn(c changes.Change, columnID uuid.UUID) (Column, error) {
	column, _, err := ColumnIn(c, columnID)
	if err == nil && column.Holds != List {
		err = changes.Refuse(http.StatusBadRequest, invalidHolds)
	}
	return column, err
}

func nameOfChoice(choice Choice) (uuid.UUID, string) { return choice.ID, choice.Name }

// CreateChoice adds the choice typed last among columnID's, offered, as addChoice does: the rule both doors call. The refusals of listColumnIn;
// invalidName (400); choiceNameTaken (409).
func CreateChoice(c changes.Change, columnID uuid.UUID, typed ChoiceRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	column, err := listColumnIn(c, columnID)
	if err != nil {
		return err
	}
	if err := refuseTaken(column.Choices, uuid.Nil, name, choiceNameTaken, nameOfChoice); err != nil {
		return err
	}
	choice := Choice{ID: uuid.Must(uuid.NewV7()), Name: name, IsOffered: true, sortOrder: nextPlace(column.Choices, func(one Choice) int64 { return one.sortOrder })}
	return saveChoice(c, columnID, Choice{}, choice)
}

// EditChoice names choiceID of columnID as typed and says whether a new entry is offered it, stopped rather than deleted, so an entry never points at
// nothing (D4), as editChoice does: the rule both doors call. NotFound for a choice the column does not hold; invalidName (400); choiceNameTaken
// (409).
func EditChoice(c changes.Change, columnID, choiceID uuid.UUID, typed ChoiceRequest) error {
	name, named := naming.Named(typed.Name)
	if !named {
		return changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	column, err := listColumnIn(c, columnID)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(column.Choices, func(choice Choice) bool { return choice.ID == choiceID })
	if at < 0 {
		return changes.NotFound
	}
	if err := refuseTaken(column.Choices, choiceID, name, choiceNameTaken, nameOfChoice); err != nil {
		return err
	}
	after := column.Choices[at]
	after.Name, after.IsOffered = name, typed.IsOffered
	return saveChoice(c, columnID, column.Choices[at], after)
}

// ReorderChoices puts columnID's choices in the order ids gives, as reorderChoices does: the rule both doors call. The refusals of listColumnIn;
// invalidOrder (400) for ids that are not exactly its choices.
func ReorderChoices(c changes.Change, columnID uuid.UUID, ids []uuid.UUID) error {
	column, err := listColumnIn(c, columnID)
	if err != nil {
		return err
	}
	return reorder(column.Choices, ids, func(choice Choice) uuid.UUID { return choice.ID },
		func(choice Choice, place int64) Choice { choice.sortOrder = place; return choice },
		func(before, after Choice) error { return saveChoice(c, columnID, before, after) })
}
