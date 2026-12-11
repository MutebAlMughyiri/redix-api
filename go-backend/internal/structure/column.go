// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/google/uuid"
)

// A column of the project, made once on Columns, and a table's columns, the ones ticked for it: what each holds, the choices it offers and the values
// it accepts (UC-013, FR-41, redix-api #193, redix-api #196).

// Choice is one choice of a list column: its id, what an entry keeps once it chooses it, its name, and whether a new entry is offered it (R9, D4).
type Choice struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	IsOffered bool      `json:"isOffered"`
	sortOrder int64
}

// Column is a column of the project, as Columns lists it, or as a table ticks it - IsRequired then saying whether the table's entries must give
// it (redix-api #196 R8) -, as the app shows it and as the web draws its field; Choices are a list column's own (D4).
type Column struct {
	ID            uuid.UUID `json:"id"`
	Key           string    `json:"key"`
	Name          string    `json:"name"`
	Holds         Holds     `json:"holds"`
	IsRequired    bool      `json:"isRequired"`
	ShowInReports bool      `json:"showInReports"`
	Action        Action    `json:"action"`
	Choices       []Choice  `json:"choices"`
	sortOrder     int64
}

// Columns is the columns every table of a project ticks, by table, each table's in the project's one order (redix-api #196 D3).
type Columns map[uuid.UUID][]Column

// ProjectColumnsOf is projectID's columns in their one order, each list column with its choices, as Columns lists them; the four besides the
// description required, as every table asks them (R13). The error is the database's.
func ProjectColumnsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) ([]Column, error) {
	rows, err := read.ProjectColumnsOf(ctx, projectID)
	choices, choicesErr := choicesOf(ctx, read, projectID)
	columns := make([]Column, 0, len(rows))
	for _, row := range rows {
		columns = append(columns, Column{ID: row.ID, Key: row.Key, Name: row.Name, Holds: Holds(row.Holds), IsRequired: Holds(row.Holds).IsAlwaysRequired(),
			ShowInReports: row.ShowInReports, Action: Action(row.Action), Choices: choices[row.ID], sortOrder: row.SortOrder})
	}
	return columns, errors.Join(err, choicesErr)
}

// ColumnsOf is the columns every table of projectID ticks, by table, in the project's order, each as required as its table says. The error is the
// database's.
func ColumnsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (Columns, error) {
	projectColumns, err := ProjectColumnsOf(ctx, read, projectID)
	ticks, ticksErr := read.TableColumnsOf(ctx, projectID)
	columns := Columns{}
	for _, column := range projectColumns {
		for _, tick := range ticks {
			if tick.ColumnID == column.ID {
				ticked := column
				ticked.IsRequired = tick.IsRequired
				columns[tick.TableID] = append(columns[tick.TableID], ticked)
			}
		}
	}
	return columns, errors.Join(err, ticksErr)
}

// choicesOf is the choices of every list column of projectID, by column, each column's in order.
func choicesOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (map[uuid.UUID][]Choice, error) {
	rows, err := read.ColumnChoicesOf(ctx, projectID)
	choices := map[uuid.UUID][]Choice{}
	for _, row := range rows {
		choices[row.ColumnID] = append(choices[row.ColumnID], Choice{ID: row.ID, Name: row.Name, IsOffered: row.IsOffered, sortOrder: row.SortOrder})
	}
	return choices, err
}

// Held is the column of columns that holds what, and whether one does: the one question everything about an entry asks of its table (R15).
func Held(columns []Column, what Holds) (Column, bool) {
	at := slices.IndexFunc(columns, func(column Column) bool { return column.Holds == what })
	if at < 0 {
		return Column{}, false
	}
	return columns[at], true
}

// Keyed is the column of columns an entry keeps a value under key for, and whether one does: never one that holds another fact of the entry.
func Keyed(columns []Column, key string) (Column, bool) {
	at := slices.IndexFunc(columns, func(column Column) bool { return column.Key == key && column.Holds.IsValue() })
	if at < 0 {
		return Column{}, false
	}
	return columns[at], true
}

// Choice is the column's choice whose id value holds; an empty one when it names none of its list's.
func (c Column) Choice(value string) Choice {
	at := slices.IndexFunc(c.Choices, func(one Choice) bool { return one.ID.String() == strings.ToLower(value) })
	if at < 0 {
		return Choice{}
	}
	return c.Choices[at]
}

// ValueMaxLength is the longest value an entry may give a column (Column.ValueMaxLength): the API's check, and the number the web's field holds
// the browser to and the app reads (redix-api #107 R8).
const ValueMaxLength = 1000

// Accepts says whether an entry may give the column value: a number or money not negative with at most two decimals; a date as yyyy-MM-dd; the id
// of a choice its list offers; or a text of at most 1,000 characters.
func (c Column) Accepts(value string) bool {
	switch c.Holds {
	case Number, Money:
		typed, ok := fixed.TypedIn(value)
		return ok && typed >= 0 && typed.IsAcceptableMoney()
	case Date:
		_, err := time.Parse(time.DateOnly, value)
		return err == nil && len(value) == 10
	case List:
		return c.Choice(value).IsOffered
	case Toggle:
		return value == On
	default:
		return utf8.RuneCountInString(value) <= ValueMaxLength
	}
}
