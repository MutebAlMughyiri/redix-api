// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package structure

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/db/store"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/platform/fixed"
	"github.com/google/uuid"
)

// A column of a set: what it holds, the choices it offers and the values it accepts (UC-013, FR-41, redix-api #193).

// Choice is one choice of a project's list: its id, what an entry keeps once it chooses it, its name, the sign it gives the entry's amount, and
// whether a new entry is offered it (R9, D4).
type Choice struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Sign      Sign      `json:"sign"`
	IsOffered bool      `json:"isOffered"`
}

// Column is a column of a set, as the app shows it and as the web draws its field; Choices are its list's, for one holding a list alone.
type Column struct {
	ID            uuid.UUID `json:"id"`
	Key           string    `json:"key"`
	Name          string    `json:"name"`
	Holds         Holds     `json:"holds"`
	IsRequired    bool      `json:"isRequired"`
	ShowInReports bool      `json:"showInReports"`
	ListID        uuid.UUID `json:"listId,omitzero"`
	Choices       []Choice  `json:"choices"`
	setID         uuid.UUID
	sortOrder     int64
}

// Columns is the columns of every set of a project, by set, each set's in order.
type Columns map[uuid.UUID][]Column

// ColumnsOf reads the columns of every set of projectID, each with its list's choices. The error is the database's.
func ColumnsOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (Columns, error) {
	rows, err := read.SetColumnsOf(ctx, projectID)
	choices, choicesErr := choicesOf(ctx, read, projectID)
	columns := Columns{}
	for _, row := range rows {
		one := row.SetColumn
		columns[one.SetID] = append(columns[one.SetID], Column{ID: one.ID, Key: one.Key, Name: one.Name, Holds: Holds(one.Holds), IsRequired: one.IsRequired,
			ShowInReports: one.ShowInReports, ListID: row.ListID, Choices: choices[row.ListID], setID: one.SetID, sortOrder: one.SortOrder})
	}
	return columns, errors.Join(err, choicesErr)
}

// choicesOf is the choices of every list of projectID, by list, each list's in order.
func choicesOf(ctx context.Context, read *store.Queries, projectID uuid.UUID) (map[uuid.UUID][]Choice, error) {
	rows, err := read.ListChoicesOf(ctx, projectID)
	choices := map[uuid.UUID][]Choice{}
	for _, row := range rows {
		choices[row.ListID] = append(choices[row.ListID], Choice{ID: row.ID, Name: row.Name, Sign: Sign(row.Sign), IsOffered: row.IsOffered})
	}
	return choices, err
}

// Held is the column of columns that holds what, and whether one does: the one question everything about an entry asks of its set (R15).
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

// isSigned says whether the column's list gives the amount a sign: a set has at most one such column (redix-api #129).
func (c Column) isSigned() bool {
	return slices.ContainsFunc(c.Choices, func(one Choice) bool { return one.Sign != Unsigned })
}

// Choice is the column's choice whose id value holds; an empty one, which gives no sign, when it names none of its list's.
func (c Column) Choice(value string) Choice {
	at := slices.IndexFunc(c.Choices, func(one Choice) bool { return one.ID.String() == strings.ToLower(value) })
	if at < 0 {
		return Choice{}
	}
	return c.Choices[at]
}

// ChosenIn is what an entry's values chose in the one column of columns whose list gives a sign: what decides the direction of its amount, and
// what a capital movement's screen names it; an empty choice for none.
func ChosenIn(columns []Column, values map[string]string) Choice {
	for _, column := range columns {
		if column.isSigned() {
			return column.Choice(values[column.Key])
		}
	}
	return Choice{}
}

// ChosenInKept is ChosenIn of an entry's values as the database keeps them. The error is of values that are not JSON.
func ChosenInKept(columns []Column, kept string) (Choice, error) {
	values := map[string]string{}
	err := json.Unmarshal([]byte(kept), &values)
	return ChosenIn(columns, values), err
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
		return ok && typed.Number >= 0 && typed.Number.IsAcceptableMoney()
	case Date:
		_, err := time.Parse(time.DateOnly, value)
		return err == nil && len(value) == 10
	case List:
		return c.Choice(value).IsOffered
	default:
		return utf8.RuneCountInString(value) <= ValueMaxLength
	}
}
