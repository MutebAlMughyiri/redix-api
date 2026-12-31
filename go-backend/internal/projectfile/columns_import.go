// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"slices"
	"strings"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// addColumns adds the columns of the file the project lacks, at its end, a list column with its choices, and to a list column it has the choices it
// lacks (G6): a column of the project of that name that holds something else is listed, columnHoldsOther (G7), and a fact of the entry a column of
// the project holds already under its own name - each fixed one - is that column.
//
//apidoc:gathers
func (i *importing) addColumns() error {
	for _, wanted := range i.file.Columns {
		where := Refusal{Owner: OwnerColumn, Column: wanted.Name}
		name, ok := i.named(wanted.Name, where)
		if !ok {
			continue
		}
		columns, err := structure.ProjectColumnsOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
		if err != nil {
			return err
		}
		if own, held := structure.Held(columns, wanted.Holds); held && !wanted.Holds.IsValue() {
			i.ownNames[name] = own.Name
			continue
		}
		column, named := columnNamed(columns, name)
		if !named {
			typed := structure.ColumnRequest{Name: name, Holds: wanted.Holds, ShowInReports: wanted.ShowInReports}
			added, err := structure.AddColumn(i.c, typed)
			if _, err := i.took("columns", where, err); err != nil {
				return err
			}
			column = structure.Column{ID: added, Name: name, Holds: wanted.Holds}
		}
		if column.Holds != wanted.Holds {
			where.Owner, where.Code, where.Value = OwnerFile, "columnHoldsOther", wanted.Name
			i.refused = append(i.refused, where)
			continue
		}
		if err := i.addChoices(column, wanted.Choices, where); err != nil {
			return err
		}
	}
	return nil
}

// addChoices adds to column, when it holds a list, the choices of wanted it lacks, a stopped one stopped.
//
//apidoc:gathers
func (i *importing) addChoices(column structure.Column, wanted []fileChoice, where Refusal) error {
	for _, choice := range wanted {
		held := func(one structure.Choice) bool { return one.Name == strings.TrimSpace(choice.Name) }
		if column.Holds != structure.List || slices.ContainsFunc(column.Choices, held) {
			continue
		}
		where.Value = choice.Name
		if _, err := i.took("choices", where, structure.CreateChoice(i.c, column.ID, structure.ChoiceRequest{Name: choice.Name})); err != nil {
			return err
		}
		if !choice.IsDisabled {
			continue
		}
		added, _, err := structure.ColumnIn(i.c, column.ID)
		if err != nil {
			return err
		}
		if at := slices.IndexFunc(added.Choices, held); at >= 0 {
			if err := structure.EditChoice(i.c, column.ID, added.Choices[at].ID, structure.ChoiceRequest{Name: choice.Name}); err != nil {
				return err
			}
		}
	}
	return nil
}

// column is the column of columns the file's name stands for: the project's own column of a fact of the entry the file names otherwise (findings
// row 467), or the one of that name; and whether one is.
func (i *importing) column(columns []structure.Column, name string) (structure.Column, bool) {
	if own, renamed := i.ownNames[strings.TrimSpace(name)]; renamed {
		name = own
	}
	return columnNamed(columns, name)
}

// columnNamed is the column of columns named name, and whether one is.
func columnNamed(columns []structure.Column, name string) (structure.Column, bool) {
	at := slices.IndexFunc(columns, func(column structure.Column) bool { return column.Name == strings.TrimSpace(name) })
	if at < 0 {
		return structure.Column{}, false
	}
	return columns[at], true
}
