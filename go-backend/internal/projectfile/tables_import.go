// Copyright 2026 Tech Details. All rights reserved.
// Use of this file is governed by the LICENSE file at the root of this repository.

package projectfile

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/google/uuid"

	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/changes"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/contracts"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/naming"
	"github.com/MutebAlMughyiri/redix-api/go-backend/internal/structure"
)

// unknownColumn is the refusal of a table ticking a column neither the file nor the project holds.
const unknownColumn = "unknownColumn"

// tableOwners is who takes a table of each kind.
var tableOwners = map[structure.TableKind]Owner{structure.NamedTable: OwnerStructure, structure.ContractTable: OwnerContract}

// addTables adds the tables of items the project lacks, each through its owner - a named table, or a contract (D6) -, and is every table of the file
// with the project's. One its owner refuses is listed, and its rows with it.
//
//apidoc:gathers
func (i *importing) addTables(items []placed) ([]place, error) {
	var places []place
	for _, one := range items {
		for _, table := range one.wanted.Tables {
			at := place{placed: one, table: table}
			added, err := i.tableOf(&at)
			var refusal changes.Refusal
			switch {
			case errors.As(err, &refusal):
				refused := at.refusal(0, tableOwners[table.Kind], refusal.Code)
				if column, named := refusal.Detail.(string); named {
					refused.Owner, refused.Column = OwnerFile, column
				}
				i.refused = append(i.refused, refused)
				continue
			case err != nil:
				return nil, err
			case added:
				i.adds["tables"]++
			}
			places = append(places, at)
		}
	}
	return places, nil
}

// tableOf finds the table of the project at is, or adds it through its owner, ticking the columns the file names - unknownColumn for one neither
// the file nor the project holds -, and says whether it was added. A contract is added under its table's name for the value agreed, none set when the
// file holds no number (D6, redix-api #197).
//
//apidoc:gathers
func (i *importing) tableOf(at *place) (added bool, err error) {
	name, ok := naming.Named(at.table.Name)
	if !ok {
		return false, changes.Refuse(http.StatusBadRequest, naming.Invalid)
	}
	held := slices.IndexFunc(at.item.Tables, func(table structure.TableView) bool { return table.Kind == at.table.Kind && table.Name == name })
	if held >= 0 {
		at.tableID = at.item.Tables[held].ID
		return false, nil
	}
	ticked, err := i.ticksOf(at.table)
	if err != nil {
		return false, err
	}
	if at.table.Kind == structure.ContractTable {
		terms := contracts.Terms{Name: name}
		if json.Unmarshal(at.table.ContractAmount, &terms.Value) != nil {
			terms.Value = 0
		}
		at.tableID, err = contracts.Add(i.c, at.item.ID, ticked, terms)
		return true, err
	}
	item, err := structure.ItemIn(i.c, at.item.ID)
	capitalTable, capitalErr := i.capitalTableNamed(at.table.CapitalTable)
	if err := errors.Join(err, capitalErr); err != nil {
		return false, err
	}
	table, err := structure.AddTable(i.c, item, name, ticked, capitalTable)
	if err != nil {
		return false, err
	}
	at.tableID = table.ID
	return true, nil
}

// capitalTableNamed is the table of «رأس المال» named name, the one a partner's table is for (redix-api #226 G8), none for no name or one the
// project lacks, which AddTable refuses for a partner's table as invalidCapitalTable.
func (i *importing) capitalTableNamed(name string) (uuid.UUID, error) {
	items, err := structure.ItemsOf(i.c.Ctx, i.c.Q, i.c.ProjectID, "")
	for _, table := range structure.BuiltInItem(items, structure.Capital).Tables {
		if name != "" && table.Title == name {
			return table.ID, err
		}
	}
	return uuid.Nil, err
}

// ticksOf is the project's columns table ticks, by their names: unknownColumn (400) for a name the project holds no column of.
func (i *importing) ticksOf(table fileTable) ([]structure.Ticked, error) {
	columns, err := structure.ProjectColumnsOf(i.c.Ctx, i.c.Q, i.c.ProjectID)
	if err != nil {
		return nil, err
	}
	var ticked []structure.Ticked
	for _, tick := range table.Columns {
		column, named := i.column(columns, tick.Name)
		if !named {
			return nil, changes.RefuseOver(http.StatusBadRequest, unknownColumn, "column", tick.Name)
		}
		ticked = append(ticked, structure.Ticked{ColumnID: column.ID, IsRequired: tick.IsRequired})
	}
	return ticked, nil
}
